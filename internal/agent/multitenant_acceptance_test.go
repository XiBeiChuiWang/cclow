package agent_test

import (
	"context"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/agent"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Exercises the production runtime/SQL paths together: interrupted admitted
// attempts, complete workload reopen, two competing workers, injected transient
// model failure, stale-owner fencing, shared capacity and per-conversation FIFO.
func TestThreeTenantTwentyRunFailureRestartAcceptance(t *testing.T) {
	ctx := t.Context()
	dsn := testutil.MySQLDSN(t)
	open := func() *storemysql.Store {
		t.Helper()
		s, e := storemysql.Open(ctx, dsn)
		if e != nil {
			t.Fatal(e)
		}
		l := core.DefaultRuntimeLimits()
		l.MaxActiveRuns = 2
		l.MaxQueuedRuns = 20
		s.SetRuntimeLimits(l)
		return s
	}
	initial := open()
	t.Cleanup(func() { initial.Close() })
	if e := initial.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	runs := []core.Run{}
	conversations := map[string]string{}
	counts := map[string]int{"a": 7, "b": 7, "c": 6}
	for _, tenant := range []string{"a", "b", "c"} {
		p := core.Principal{TenantID: tenant, SubjectType: "application", SubjectID: "service"}
		if _, _, e := initial.MutateResource(ctx, p, core.ResourceMutation{Kind: "tenant", ID: tenant, Body: []byte(`{"enabled":true,"limits":{"max_active_runs":1}}`), Key: "limits"}); e != nil {
			t.Fatal(e)
		}
		conv := ""
		for i := 0; i < counts[tenant]; i++ {
			r := input(t, initial, tenant, conv, fmt.Sprintf("%s:%d", tenant, i))
			conv = r.ConversationID
			runs = append(runs, r)
		}
		conversations[tenant] = conv
	}
	type interrupted struct {
		claim   core.ClaimedRun
		attempt core.Attempt
	}
	old := []interrupted{}
	for i := 0; i < 2; i++ {
		claim, e := initial.Claim(ctx, "lost-process", 100*time.Millisecond)
		if e != nil || claim == nil {
			t.Fatal(claim, e)
		}
		if _, e = initial.Admit(ctx, claim.Lease); e != nil {
			t.Fatal(e)
		}
		a, e := initial.StartAttempt(ctx, claim.Lease, core.ModelRequest{})
		if e != nil {
			t.Fatal(e)
		}
		old = append(old, interrupted{*claim, a})
	}
	// Closing the repository loses the process without finishing any admitted Run.
	if e := initial.Close(); e != nil {
		t.Fatal(e)
	}
	first, second := open(), open()
	defer first.Close()
	defer second.Close()
	var mu sync.Mutex
	active, maximum := 0, 0
	byTenant := map[string]int{}
	last := map[string]int{"a": -1, "b": -1, "c": -1}
	failedOnce := false
	completed := 0
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	provider := providerFunc(func(ctx context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		text := q.Messages[len(q.Messages)-1].Content
		parts := strings.Split(text, ":")
		if len(parts) != 2 {
			return core.ModelResponse{}, core.Invalid("BAD_TEST_INPUT", "invalid tenant ordinal")
		}
		ordinal, e := strconv.Atoi(parts[1])
		if e != nil {
			return core.ModelResponse{}, e
		}
		mu.Lock()
		active++
		maximum = max(maximum, active)
		byTenant[q.TenantID]++
		if active > 2 || byTenant[q.TenantID] > 1 {
			t.Error("capacity exceeded", active, q.TenantID, byTenant[q.TenantID])
		}
		if ordinal != last[q.TenantID]+1 {
			t.Error("FIFO violated", text, last[q.TenantID])
		}
		shouldFail := text == "a:2" && !failedOnce
		if shouldFail {
			failedOnce = true
		}
		mu.Unlock()
		defer func() { mu.Lock(); active--; byTenant[q.TenantID]--; mu.Unlock() }()
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-ctx.Done():
			return core.ModelResponse{}, ctx.Err()
		}
		if shouldFail {
			return core.ModelResponse{}, &core.Error{Code: "INJECTED_UNAVAILABLE", Message: "controlled transient model failure", HTTPStatus: 503, Retryable: true}
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-ctx.Done():
			return core.ModelResponse{}, ctx.Err()
		}
		mu.Lock()
		last[q.TenantID] = ordinal
		completed++
		mu.Unlock()
		return core.ModelResponse{Text: "answer " + text, FinishReason: "stop"}, nil
	})
	startWorker := func(s *storemysql.Store) *agent.Runtime {
		r := agent.New(s, provider, agent.Options{MaxActive: 8, PollInterval: 5 * time.Millisecond, LeaseDuration: 300 * time.Millisecond})
		r.Start(ctx)
		return r
	}
	workers := []*agent.Runtime{startWorker(first), startWorker(second)}
	defer func() {
		for _, w := range workers {
			if e := w.Close(context.Background()); e != nil {
				t.Error(e)
			}
		}
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(4 * time.Second):
			t.Fatal("recovered model work did not start")
		}
	}
	for _, lost := range old {
		e := first.CommitResponse(ctx, lost.claim.Lease, lost.attempt, core.ModelResponse{Text: "stale owner result", FinishReason: "stop"})
		if e != core.ErrLeaseLost {
			t.Fatal("stale process committed", e)
		}
	}
	releaseOnce.Do(func() { close(release) })
	for _, r := range runs {
		saved := wait(t, first, r, "succeeded")
		if saved.ModelStepCount != 1 || saved.CancelRequested {
			t.Fatal(saved)
		}
	}
	mu.Lock()
	if maximum != 2 || completed != 20 || !failedOnce {
		t.Error("incomplete acceptance", maximum, completed, failedOnce)
	}
	for tenant, n := range counts {
		if last[tenant] != n-1 {
			t.Error("tenant incomplete", tenant, last[tenant])
		}
	}
	mu.Unlock()
	for tenant, conv := range conversations {
		messages, e := first.Messages(ctx, tenant, conv, 0, 100)
		if e != nil || len(messages) != counts[tenant]*2 {
			t.Fatal("duplicate/lost input or result after restart", tenant, len(messages), e)
		}
		for i := 0; i < counts[tenant]; i++ {
			if messages[i*2].Role != "user" || messages[i*2].Content[0].Text != fmt.Sprintf("%s:%d", tenant, i) || messages[i*2+1].Role != "assistant" {
				t.Fatal("committed FIFO mismatch", tenant, i, messages)
			}
		}
	}
}
