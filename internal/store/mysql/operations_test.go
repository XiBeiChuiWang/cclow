package mysql_test

import (
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
)

func TestPendingMaintenanceSurvivesStoreReopen(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	op, _, e := s.SubmitCompaction(ctx, principal("a"), c.ID, "focus", "maintenance", cfg("a"))
	if e != nil {
		t.Fatal(e)
	}
	next, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer next.Close()
	claim, e := next.Claim(ctx, "new", time.Second)
	if e != nil || claim.Run.ID != op.RunID || claim.Run.Trigger != "compaction" {
		t.Fatal("maintenance queue lost", claim, e)
	}
	messages, e := next.Messages(ctx, "a", c.ID, 0, 100)
	if e != nil || len(messages) != 0 {
		t.Fatal("maintenance became user input", messages, e)
	}
}

func TestMaintenanceSummaryCompletionIsAtomicAcrossReopen(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	submit(t, s, c, "question", "normal")
	first, e := s.Claim(ctx, "one", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	history, e := s.Admit(ctx, first.Lease)
	if e != nil {
		t.Fatal(e)
	}
	a, e := s.StartAttempt(ctx, first.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, first.Lease, a, core.ModelResponse{Text: "answer", FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	op, _, e := s.SubmitCompaction(ctx, principal("a"), c.ID, "focus", "compact", cfg("a"))
	if e != nil {
		t.Fatal(e)
	}
	claim, e := s.Claim(ctx, "one", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	state, e := s.ContextState(ctx, claim.Lease)
	if e != nil {
		t.Fatal(e)
	}
	summary, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{Purpose: "compaction"})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitCompaction(ctx, claim.Lease, core.Compaction{ID: core.NewID("compaction"), Summary: "summary", CoveredUntilSeq: history[0].Seq, FirstKeptSeq: state.Messages[1].Seq, ModelAttemptID: summary.ID}, core.ModelResponse{Text: "summary", FinishReason: "stop"}, state.LastMessageSeq); e != nil {
		t.Fatal(e)
	}
	next, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer next.Close()
	saved, e := next.GetOperation(ctx, "a", op.ID)
	if e != nil || saved.Status != "succeeded" || saved.Result["compaction_id"] == nil {
		t.Fatal("summary and operation not committed together", saved, e)
	}
	if again, e := next.Claim(ctx, "new", time.Second); e != nil || again != nil {
		t.Fatal("committed maintenance replayed", again, e)
	}
}
