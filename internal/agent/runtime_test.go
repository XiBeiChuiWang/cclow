package agent_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/agent"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
)

type providerFunc func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error)

func (f providerFunc) Generate(c context.Context, r core.ModelRequest, e func(core.Delta)) (core.ModelResponse, error) {
	return f(c, r, e)
}
func store(t *testing.T) *storemysql.Store {
	t.Helper()
	s, e := storemysql.Open(context.Background(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.Migrate(context.Background()); e != nil {
		t.Fatal(e)
	}
	return s
}
func input(t *testing.T, s *storemysql.Store, tenant, conv, text string) core.Run {
	t.Helper()
	p := core.Principal{TenantID: tenant, SubjectType: "application", SubjectID: "service"}
	if conv == "" {
		c, _, e := s.CreateConversation(context.Background(), p, core.CreateConversation{AgentID: "agent", BindingID: "binding"}, core.NewID("key"))
		if e != nil {
			t.Fatal(e)
		}
		conv = c.ID
	}
	r, _, e := s.SubmitRun(context.Background(), p, conv, core.CreateRun{SourceRequestID: core.NewID("source"), Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: text}}}}, core.NewID("key"), core.AgentConfig{TenantID: tenant, AgentID: "agent", BindingID: "binding", Version: "v1", SystemPrompt: "Answer", MaxAttempts: 3, MaxSteps: 24, MaxRunSeconds: 10})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func wait(t *testing.T, s *storemysql.Store, r core.Run, status string) core.Run {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v, e := s.GetRun(context.Background(), r.TenantID, r.ID)
		if e != nil {
			t.Fatal(e)
		}
		if v.Status == status {
			return v
		}
		if v.Terminal() {
			t.Fatalf("unexpected terminal run: %#v", v)
		}
		time.Sleep(5 * time.Millisecond)
	}
	v, _ := s.GetRun(context.Background(), r.TenantID, r.ID)
	t.Fatalf("timed out expecting %s: %#v", status, v)
	return core.Run{}
}
func start(t *testing.T, s *storemysql.Store, p core.ModelProvider, max int) *agent.Runtime {
	t.Helper()
	r := agent.New(s, p, agent.Options{MaxActive: max, PollInterval: 5 * time.Millisecond, LeaseDuration: 300 * time.Millisecond})
	r.Start(context.Background())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if e := r.Close(ctx); e != nil {
			t.Error(e)
		}
	})
	return r
}

func TestRuntimeSerialHistoryAndGlobalConcurrency(t *testing.T) {
	s := store(t)
	first := input(t, s, "a", "", "first")
	second := input(t, s, "a", first.ConversationID, "second")
	other := input(t, s, "b", "", "other")
	var active, maximum atomic.Int32
	var mu sync.Mutex
	histories := map[string]int{}
	p := providerFunc(func(ctx context.Context, req core.ModelRequest, emit func(core.Delta)) (core.ModelResponse, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := maximum.Load(); n > old && !maximum.CompareAndSwap(old, n); old = maximum.Load() {
		}
		text := req.Messages[len(req.Messages)-1].Content
		mu.Lock()
		histories[text] = len(req.Messages)
		mu.Unlock()
		emit(core.Delta{Type: "assistant.delta", Text: "partial"})
		select {
		case <-time.After(50 * time.Millisecond):
			return core.ModelResponse{Text: "answer " + text, FinishReason: "stop"}, nil
		case <-ctx.Done():
			return core.ModelResponse{}, ctx.Err()
		}
	})
	start(t, s, p, 2)
	wait(t, s, first, "succeeded")
	wait(t, s, second, "succeeded")
	wait(t, s, other, "succeeded")
	if maximum.Load() != 2 {
		t.Fatalf("global active maximum=%d", maximum.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if histories["first"] != 2 || histories["second"] != 4 || histories["other"] != 2 {
		t.Fatalf("history admission: %#v", histories)
	}
}
func TestRuntimeCancellationAndShutdownHaveDifferentSemantics(t *testing.T) {
	s := store(t)
	r := input(t, s, "a", "", "wait")
	started := make(chan struct{})
	var once sync.Once
	p := providerFunc(func(ctx context.Context, _ core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return core.ModelResponse{}, ctx.Err()
	})
	runtime := start(t, s, p, 1)
	<-started
	if _, _, e := s.RequestCancel(context.Background(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "service"}, r.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	wait(t, s, r, "canceled")
	second := input(t, s, "a", r.ConversationID, "shutdown")
	wait(t, s, second, "running")
	deadline := time.Now().Add(time.Second)
	for {
		v, _ := s.GetRun(context.Background(), "a", second.ID)
		if v.AttemptCount > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("model attempt never started")
		}
		time.Sleep(time.Millisecond)
	}
	if e := runtime.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
	saved, _ := s.GetRun(context.Background(), "a", second.ID)
	if saved.Status == "canceled" || saved.Terminal() {
		t.Fatalf("shutdown changed task outcome: %#v", saved)
	}
	start(t, s, providerFunc(func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
		return core.ModelResponse{Text: "resumed", FinishReason: "stop"}, nil
	}), 1)
	finished := wait(t, s, second, "succeeded")
	if finished.AttemptCount != 2 {
		t.Fatalf("recovered attempts=%d", finished.AttemptCount)
	}
}
func TestRuntimeModelRetriesAreBoundedAndInputIsNotDuplicated(t *testing.T) {
	s := store(t)
	r := input(t, s, "a", "", "retry")
	var calls atomic.Int32
	start(t, s, providerFunc(func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
		calls.Add(1)
		return core.ModelResponse{}, &core.Error{Code: "MODEL_RATE_LIMITED", Message: "retry", HTTPStatus: 502, Retryable: true}
	}), 1)
	finished := wait(t, s, r, "failed")
	if calls.Load() != 3 || finished.AttemptCount != 3 {
		t.Fatalf("retry budget: %d %#v", calls.Load(), finished)
	}
	messages, e := s.Messages(context.Background(), "a", r.ConversationID, 0, 100)
	if e != nil || len(messages) != 1 {
		t.Fatalf("retry duplicated input: %#v %v", messages, e)
	}
}
func TestSlowObserverCannotBlockRuntime(t *testing.T) {
	s := store(t)
	r := input(t, s, "a", "", "many deltas")
	runtime := agent.New(s, providerFunc(func(_ context.Context, _ core.ModelRequest, emit func(core.Delta)) (core.ModelResponse, error) {
		for range 200 {
			emit(core.Delta{Type: "assistant.delta", Text: "x"})
		}
		return core.ModelResponse{Text: "done", FinishReason: "stop"}, nil
	}), agent.Options{MaxActive: 1, PollInterval: 5 * time.Millisecond, LeaseDuration: time.Second})
	ch, unsubscribe := runtime.Subscribe("a", r.ConversationID)
	defer unsubscribe()
	runtime.Start(context.Background())
	defer runtime.Close(context.Background())
	wait(t, s, r, "succeeded")
	n := 0
	for range ch {
		n++
	}
	if n > 64 {
		t.Fatalf("unbounded observer buffer: %d", n)
	}
}
