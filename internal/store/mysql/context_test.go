package mysql_test

import (
	"encoding/json"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestCompactionCommitKeepsRawHistoryAndRejectsConflicts(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	submit(t, s, c, "old question", "first")
	first, e := s.Claim(ctx, "one", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s.Admit(ctx, first.Lease)
	a, e := s.StartAttempt(ctx, first.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, first.Lease, a, core.ModelResponse{Text: "old answer", FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	submit(t, s, c, "current question", "second")
	claim, e := s.Claim(ctx, "one", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	history, e := s.Admit(ctx, claim.Lease)
	if e != nil {
		t.Fatal(e)
	}
	state, e := s.ContextState(ctx, claim.Lease)
	if e != nil || len(state.Messages) != 3 {
		t.Fatal(state, e)
	}
	summary, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{Purpose: "compaction"})
	if e != nil {
		t.Fatal(e)
	}
	comp := core.Compaction{ID: core.NewID("compaction"), RunID: claim.Run.ID, Summary: "old conversation summary", CoveredUntilSeq: history[1].Seq, FirstKeptSeq: history[2].Seq, SourceConfigVersion: "v1", ModelAttemptID: summary.ID, StrategyVersion: "v1"}
	response := core.ModelResponse{Text: comp.Summary, FinishReason: "stop"}
	bad := comp
	bad.BaseCompactionID = "missing"
	if e = s.CommitCompaction(ctx, claim.Lease, bad, response, state.LastMessageSeq); core.AsError(e).Code != "CONTEXT_CONFLICT" {
		t.Fatal("stale base accepted", e)
	}
	// Receiving another queued input appends events, but does not alter admitted history.
	submit(t, s, c, "not yet visible", "third")
	if e = s.CommitCompaction(ctx, claim.Lease, comp, response, state.LastMessageSeq); e != nil {
		t.Fatal(e)
	}
	next, e := s.ContextState(ctx, claim.Lease)
	if e != nil || next.Compaction == nil || len(next.Messages) != 1 || (core.Input{Content: next.Messages[0].Content}).Text() != "current question" {
		t.Fatal(next, e)
	}
	raw, e := s.Messages(ctx, "a", c.ID, 0, 100)
	if e != nil || len(raw) != 3 {
		t.Fatal("compaction deleted history", raw, e)
	}
	final, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, claim.Lease, final, core.ModelResponse{Text: "current answer", FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	third, e := s.Claim(ctx, "next", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	messages, e := s.Admit(ctx, third.Lease)
	if e != nil || len(messages) != 3 {
		t.Fatal(messages, e)
	}
	state, e = s.ContextState(ctx, third.Lease)
	if e != nil {
		t.Fatal(e)
	}
	attempt, e := s.StartAttempt(ctx, third.Lease, core.ModelRequest{Purpose: "compaction"})
	if e != nil {
		t.Fatal(e)
	}
	subsequent := core.Compaction{ID: core.NewID("compaction"), Summary: "combined summary", CoveredUntilSeq: messages[1].Seq, FirstKeptSeq: messages[2].Seq, BaseCompactionID: comp.ID, ModelAttemptID: attempt.ID, StrategyVersion: "v1"}
	oversized := subsequent
	oversized.Summary = strings.Repeat("x", 4096)
	if e = s.CommitCompaction(ctx, third.Lease, oversized, core.ModelResponse{Text: oversized.Summary, FinishReason: "stop"}, state.LastMessageSeq); core.AsError(e).Code != "INVALID_SUMMARY" {
		t.Fatal("oversized summary changed projection", e)
	}
	if e = s.CommitCompaction(ctx, claim.Lease, subsequent, core.ModelResponse{Text: subsequent.Summary, FinishReason: "stop"}, state.LastMessageSeq); e != core.ErrLeaseLost {
		t.Fatal("old lease replaced summary", e)
	}
	if e = s.CommitCompaction(ctx, third.Lease, subsequent, core.ModelResponse{Text: subsequent.Summary, FinishReason: "stop"}, state.LastMessageSeq); e != nil {
		t.Fatal(e)
	}
	latest, e := s.ContextState(ctx, third.Lease)
	if e != nil || latest.Compaction.BaseCompactionID != comp.ID || len(latest.Messages) != 1 {
		t.Fatal("successive summary chain invalid", latest, e)
	}

}
func TestCanceledCompactionDoesNotChangeProjection(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	r := submit(t, s, c, "question", "first")
	claim, e := s.Claim(ctx, "one", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	messages, e := s.Admit(ctx, claim.Lease)
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{Purpose: "compaction"})
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.RequestCancel(ctx, principal("a"), r.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	comp := core.Compaction{ID: core.NewID("compaction"), Summary: "summary", CoveredUntilSeq: messages[0].Seq, ModelAttemptID: a.ID}
	if e = s.CommitCompaction(ctx, claim.Lease, comp, core.ModelResponse{Text: "summary"}, messages[0].Seq); core.AsError(e).Code != "RUN_CANCELING" {
		t.Fatal(e)
	}
	state, e := s.ContextState(ctx, claim.Lease)
	if e != nil || state.Compaction != nil {
		t.Fatal("cancel changed context", state, e)
	}
}

func TestSummaryAttemptsAndOverflowRecoverySurviveStoreReopen(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	r := submit(t, s, c, "question", "first")
	claim, e := s.Claim(ctx, "one", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s.Admit(ctx, claim.Lease)
	summary, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{Purpose: "compaction"})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.FailAttempt(ctx, claim.Lease, summary.ID, core.Conflict("SUMMARY_FAILED", "fixture")); e != nil {
		t.Fatal(e)
	}
	if _, e = s.StartAttempt(ctx, claim.Lease, core.ModelRequest{}); e != nil {
		t.Fatal(e)
	}
	if e = s.MarkContextOverflow(ctx, claim.Lease); e != nil {
		t.Fatal(e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	saved, e := reopened.GetRun(ctx, "a", r.ID)
	if e != nil || saved.StepAttemptCount != 1 || saved.SummaryAttemptCount != 1 || saved.AttemptCount != 2 || !saved.ForceContextCompaction {
		t.Fatal("attempt budgets or overflow control lost", saved, e)
	}
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), "force_context_compaction") {
		t.Fatal("internal recovery flag leaked to public API")
	}
	if e = reopened.MarkContextOverflow(ctx, claim.Lease); core.AsError(e).Code != "MODEL_CONTEXT_OVERFLOW" {
		t.Fatal("overflow could be retried indefinitely after restart", e)
	}
}
