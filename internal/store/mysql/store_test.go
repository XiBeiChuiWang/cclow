package mysql_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	contextbuilder "github.com/XiBeiChuiWang/cclow/internal/context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
)

var ctx = context.Background()

func setup(t *testing.T) (*storemysql.Store, string) {
	t.Helper()
	dsn := testutil.MySQLDSN(t)
	s, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatalf("repeat migration: %v", e)
	}
	return s, dsn
}
func principal(tenant string) core.Principal {
	return core.Principal{TenantID: tenant, SubjectType: "application", SubjectID: "service"}
}
func conversation(t *testing.T, s *storemysql.Store, tenant, external string) core.Conversation {
	t.Helper()
	c, _, e := s.CreateConversation(ctx, principal(tenant), core.CreateConversation{BindingID: "binding", AgentID: "agent", ExternalContextKey: external}, core.NewID("request"))
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func cfg(tenant string) core.AgentConfig {
	return core.AgentConfig{TenantID: tenant, BindingID: "binding", AgentID: "agent", Version: "version1", MaxAttempts: 3, MaxSteps: 24, MaxRunSeconds: 600}
}
func submit(t *testing.T, s *storemysql.Store, c core.Conversation, text, source string) core.Run {
	t.Helper()
	r, _, e := s.SubmitRun(ctx, principal(c.TenantID), c.ID, core.CreateRun{SourceRequestID: source, Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: text}}}}, source, cfg(c.TenantID))
	if e != nil {
		t.Fatal(e)
	}
	return r
}

func TestSubmissionDedupAndIsolation(t *testing.T) {
	s, _ := setup(t)
	a := conversation(t, s, "tenant_a", "shared")
	b := conversation(t, s, "tenant_b", "shared")
	if a.ID == b.ID {
		t.Fatal("tenants shared a conversation")
	}
	if _, e := s.GetConversation(ctx, "tenant_b", a.ID); core.AsError(e).HTTPStatus != 404 {
		t.Fatalf("cross tenant read: %v", e)
	}
	cmd := core.CreateRun{SourceRequestID: "same-source", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "hello"}}}}
	var wg sync.WaitGroup
	ids := make(chan string, 8)
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			r, _, e := s.SubmitRun(ctx, principal("tenant_a"), a.ID, cmd, "same-key", cfg("tenant_a"))
			if e != nil {
				errs <- e
				return
			}
			ids <- r.ID
		})
	}
	wg.Wait()
	close(ids)
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	id := ""
	for v := range ids {
		if id != "" && id != v {
			t.Fatal("duplicate run created")
		}
		id = v
	}
	if id == "" {
		t.Fatal("no run created")
	}
	r, replayed, e := s.SubmitRun(ctx, principal("tenant_a"), a.ID, cmd, "another-key", cfg("tenant_a"))
	if e != nil || !replayed || r.ID != id {
		t.Fatalf("source dedup: %#v %v %v", r, replayed, e)
	}
	cmd.Input.Content[0].Text = "changed"
	if _, _, e = s.SubmitRun(ctx, principal("tenant_a"), a.ID, cmd, "same-key", cfg("tenant_a")); core.AsError(e).HTTPStatus != 409 {
		t.Fatalf("conflicting input: %v", e)
	}
	if _, _, e = s.SubmitRun(ctx, principal("tenant_b"), a.ID, cmd, "cross-key", cfg("tenant_b")); core.AsError(e).HTTPStatus != 404 {
		t.Fatalf("cross tenant write: %v", e)
	}
}

func TestClaimsFIFOAndInputAdmission(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "tenant_a", "")
	first := submit(t, s, c, "first", "source1")
	second := submit(t, s, c, "second", "source2")
	m, e := s.Messages(ctx, "tenant_a", c.ID, 0, 100)
	if e != nil || len(m) != 0 {
		t.Fatalf("queued input leaked: %v %v", m, e)
	}
	claim, e := s.Claim(ctx, "owner1", time.Second)
	if e != nil || claim == nil || claim.Run.ID != first.ID {
		t.Fatalf("first claim: %#v %v", claim, e)
	}
	other, e := s.Claim(ctx, "owner2", time.Second)
	if e != nil || other != nil {
		t.Fatalf("parallel same-conversation claim: %#v %v", other, e)
	}
	m, e = s.Admit(ctx, claim.Lease)
	if e != nil || len(m) != 1 || m[0].Content[0].Text != "first" {
		t.Fatalf("admission: %#v %v", m, e)
	}
	if _, e = s.Admit(ctx, claim.Lease); e != nil {
		t.Fatal(e)
	}
	m, _ = s.Messages(ctx, "tenant_a", c.ID, 0, 100)
	if len(m) != 1 {
		t.Fatal("input admitted twice")
	}
	attempt, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, claim.Lease, attempt, core.ModelResponse{Text: "answer", FinishReason: "stop", Usage: core.Usage{InputTokens: 4, OutputTokens: 2, TotalTokens: 6}}); e != nil {
		t.Fatal(e)
	}
	claim, e = s.Claim(ctx, "owner2", time.Second)
	if e != nil || claim == nil || claim.Run.ID != second.ID {
		t.Fatalf("second claim: %#v %v", claim, e)
	}
	m, e = s.Admit(ctx, claim.Lease)
	if e != nil || len(m) != 3 || m[2].Content[0].Text != "second" {
		t.Fatalf("history: %#v %v", m, e)
	}
	snap, e := s.Snapshot(ctx, "tenant_a", c.ID, 100)
	if e != nil || len(snap.Messages) != 3 || snap.LastEventID != c.ID+":"+snap.UpToSeq {
		t.Fatalf("snapshot: %#v %v", snap, e)
	}
	events, e := s.Events(ctx, "tenant_a", c.ID, 0, 100)
	if e != nil || len(events.Items) < 5 || events.NextAfterEventID != snap.LastEventID {
		t.Fatalf("events: %#v %v", events, e)
	}
}

func TestLeaseRecoveryRejectsStaleOwner(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "tenant_a", "")
	r := submit(t, s, c, "hello", "source")
	old, e := s.Claim(ctx, "old", 30*time.Millisecond)
	if e != nil || old == nil {
		t.Fatal(e)
	}
	if _, e = s.Admit(ctx, old.Lease); e != nil {
		t.Fatal(e)
	}
	attempt, e := s.StartAttempt(ctx, old.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	time.Sleep(50 * time.Millisecond)
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	next, e := reopened.Claim(ctx, "new", time.Second)
	if e != nil || next == nil || next.Run.ID != r.ID || next.Lease.Epoch <= old.Lease.Epoch {
		t.Fatalf("recovery: %#v %v", next, e)
	}
	if e = s.CommitResponse(ctx, old.Lease, attempt, core.ModelResponse{Text: "stale", FinishReason: "stop"}); !errors.Is(e, core.ErrLeaseLost) {
		t.Fatalf("stale write accepted: %v", e)
	}
	if e = reopened.Finish(ctx, next.Lease, "canceled", nil); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetRun(ctx, "tenant_a", r.ID)
	if e != nil || saved.Status != "canceled" {
		t.Fatalf("reopened state: %#v %v", saved, e)
	}
}

func TestCancellationDoesNotOverwriteCompleted(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "tenant_a", "")
	queued := submit(t, s, c, "queued", "q")
	r, _, e := s.RequestCancel(ctx, principal("tenant_a"), queued.ID, "cancel-q")
	if e != nil || r.Status != "canceled" {
		t.Fatalf("queued cancel: %#v %v", r, e)
	}
	active := submit(t, s, c, "complete", "r")
	cl, e := s.Claim(ctx, "owner", time.Second)
	if e != nil || cl == nil {
		t.Fatal(e)
	}
	s.Admit(ctx, cl.Lease)
	at, e := s.StartAttempt(ctx, cl.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, cl.Lease, at, core.ModelResponse{Text: "done", FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	r, _, e = s.RequestCancel(ctx, principal("tenant_a"), active.ID, "cancel-done")
	if e != nil || r.Status != "succeeded" {
		t.Fatalf("terminal overwritten: %#v %v", r, e)
	}
}

func TestPaginationCursorIsBoundToTenantAndFilters(t *testing.T) {
	s, _ := setup(t)
	conversation(t, s, "a", "")
	conversation(t, s, "a", "")
	conversation(t, s, "b", "")
	page, e := s.ListConversations(ctx, "a", core.ListOptions{Limit: 1})
	if e != nil || len(page.Items) != 1 || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("page: %#v %v", page, e)
	}
	next, e := s.ListConversations(ctx, "a", core.ListOptions{Limit: 1, Cursor: page.NextCursor})
	if e != nil || len(next.Items) != 1 || next.Items[0].ID == page.Items[0].ID {
		t.Fatalf("next: %#v %v", next, e)
	}
	if _, e = s.ListConversations(ctx, "b", core.ListOptions{Limit: 1, Cursor: page.NextCursor}); e == nil {
		t.Fatal("foreign cursor accepted")
	}
	if _, e = s.ListConversations(ctx, "a", core.ListOptions{Limit: 1, Status: "archived", Cursor: page.NextCursor}); e == nil {
		t.Fatal("cursor reused with changed filter")
	}
}

func TestPersistedCancellationWinsBeforeFailureCompletion(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	r := submit(t, s, c, "cancel race", "race")
	claim, e := s.Claim(ctx, "owner", time.Second)
	if e != nil || claim == nil {
		t.Fatal(e)
	}
	if _, _, e = s.RequestCancel(ctx, principal("a"), r.ID, "cancel-first"); e != nil {
		t.Fatal(e)
	}
	if e = s.Finish(ctx, claim.Lease, "failed", core.Conflict("MODEL_FAILED", "model failed after cancellation")); e != nil {
		t.Fatal(e)
	}
	got, e := s.GetRun(ctx, "a", r.ID)
	if e != nil || got.Status != "canceled" || got.Error != nil {
		t.Fatalf("persisted cancellation overwritten: %#v %v", got, e)
	}
}

func TestConcurrentExternalContextCreation(t *testing.T) {
	s, dsn := setup(t)
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("CREATE TRIGGER delay_new_conversation BEFORE INSERT ON conversations FOR EACH ROW DO SLEEP(0.05)"); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	ids := make(chan string, 8)
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			c, _, e := s.CreateConversation(ctx, principal("a"), core.CreateConversation{BindingID: "binding", AgentID: "agent", ExternalContextKey: "same"}, core.NewID("req"))
			if e != nil {
				errs <- e
			} else {
				ids <- c.ID
			}
		})
	}
	wg.Wait()
	close(ids)
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	id := ""
	for v := range ids {
		if id != "" && v != id {
			t.Fatal("multiple conversations")
		}
		id = v
	}
}
func TestConcurrentSourceIDAcrossConversations(t *testing.T) {
	s, dsn := setup(t)
	a := conversation(t, s, "a", "one")
	b := conversation(t, s, "a", "two")
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("CREATE TRIGGER delay_source BEFORE INSERT ON inbound_requests FOR EACH ROW DO SLEEP(0.05)"); e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, c := range []core.Conversation{a, b} {
		go func() {
			<-start
			_, _, e := s.SubmitRun(ctx, principal("a"), c.ID, core.CreateRun{SourceRequestID: "shared-source", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "hello"}}}}, core.NewID("req"), cfg("a"))
			errs <- e
		}()
	}
	close(start)
	succeeded, conflicted := 0, 0
	for range 2 {
		e := <-errs
		if e == nil {
			succeeded++
		} else if core.AsError(e).Code == "SOURCE_REQUEST_CONFLICT" {
			conflicted++
		} else {
			t.Errorf("unclassified collision: %v", e)
		}
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatal(succeeded, conflicted)
	}
}
func TestHistoryLimitRejectsInsteadOfOmittingCurrentInput(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	for i := 1; i <= 10001; i++ {
		m := core.Message{ID: core.NewID("msg"), ConversationID: c.ID, RunID: "old", Role: "user", Seq: fmt.Sprint(i), Content: []core.ContentBlock{{Type: "text", Text: "old"}}}
		raw, _ := json.Marshal(m)
		if _, e = tx.Exec("INSERT INTO messages (tenant_id,conversation_id,id,run_id,seq,data,reasoning_content) VALUES (?,?,?,?,?,?,?)", "a", c.ID, m.ID, "old", i, raw, ""); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = tx.Exec("UPDATE conversations SET next_seq=10001 WHERE tenant_id='a' AND id=?", c.ID); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	submit(t, s, c, "CURRENT INPUT", "current")
	claim, e := s.Claim(ctx, "worker", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	history, e := s.Admit(ctx, claim.Lease)
	if e == nil {
		last := history[len(history)-1]
		if (core.Input{Content: last.Content}).Text() != "CURRENT INPUT" {
			t.Fatal("current input silently omitted")
		}
	} else if core.AsError(e).Code != "HISTORY_LIMIT_EXCEEDED" {
		t.Fatal(e)
	}
	if e = s.Finish(ctx, claim.Lease, "failed", core.Conflict("HISTORY_LIMIT_EXCEEDED", "history limit")); e != nil {
		t.Fatal(e)
	}
	op, _, e := s.SubmitCompaction(ctx, principal("a"), c.ID, "", "repair", cfg("a"))
	if e != nil {
		t.Fatal(e)
	}
	maintenance, e := s.Claim(ctx, "maintenance", 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	state, e := s.ContextState(ctx, maintenance.Lease)
	if e != nil {
		t.Fatal("manual compaction cannot recover long history", e)
	}
	plan, e := contextbuilder.New(nil).Plan(maintenance.Config, state, nil, true)
	if e != nil || !plan.NeedsCompaction {
		t.Fatal(plan, e)
	}
	a, e := s.StartAttempt(ctx, maintenance.Lease, plan.SummaryRequest)
	if e != nil {
		t.Fatal(e)
	}
	v := core.Compaction{ID: core.NewID("compaction"), Summary: "checkpoint", CoveredUntilSeq: plan.CoveredUntilSeq, FirstKeptSeq: plan.FirstKeptSeq, ModelAttemptID: a.ID}
	if e = s.CommitCompaction(ctx, maintenance.Lease, v, core.ModelResponse{Text: v.Summary, FinishReason: "stop"}, state.LastMessageSeq); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetOperation(ctx, "a", op.ID)
	if e != nil || saved.Status != "succeeded" {
		t.Fatal(saved, e)
	}
}
