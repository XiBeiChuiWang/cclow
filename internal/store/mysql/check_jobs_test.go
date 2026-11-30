package mysql_test

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"testing"
	"time"
)

func checkResource() core.ControlResource {
	return core.ControlResource{TenantID: "a", Kind: "model-profiles", ID: "model", RevisionID: "revision", Version: 1, Body: []byte(`{"id":"model"}`)}
}
func TestCheckJobLeaseRecoveryAndCancellationAreDurable(t *testing.T) {
	s, dsn := setup(t)
	op, dup, e := s.CreateCheck(ctx, principal("a"), checkResource(), core.CheckCommand{}, cfg("a"), "check")
	if e != nil || dup || op.Status != "queued" {
		t.Fatal(op, e)
	}
	replay, dup, e := s.CreateCheck(ctx, principal("a"), checkResource(), core.CheckCommand{}, cfg("a"), "check")
	if e != nil || !dup || replay.ID != op.ID {
		t.Fatal(replay, e)
	}
	first, e := s.ClaimCheck(ctx, "one", 20*time.Millisecond)
	if e != nil || first == nil {
		t.Fatal(first, e)
	}
	time.Sleep(30 * time.Millisecond)
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	second, e := reopened.ClaimCheck(ctx, "two", time.Second)
	if e != nil || second == nil || second.Epoch <= first.Epoch {
		t.Fatal(second, e)
	}
	if e = s.CompleteCheck(ctx, *first, map[string]any{"connected": true}, nil); e != core.ErrLeaseLost {
		t.Fatal("stale check completed", e)
	}
	if _, _, e = s.CancelCheck(ctx, principal("a"), op.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	if canceled, e := reopened.RenewCheck(ctx, *second, time.Second); e != nil || !canceled {
		t.Fatal(canceled, e)
	}
	if e = reopened.CompleteCheck(ctx, *second, map[string]any{"connected": true}, nil); e != nil {
		t.Fatal(e)
	}
	saved, e := reopened.GetOperation(ctx, "a", op.ID)
	if e != nil || saved.Status != "canceled" || saved.Result != nil {
		t.Fatal(saved, e)
	}
}
func TestCheckAdmissionScopeAndBoundedRecovery(t *testing.T) {
	s, _ := setup(t)
	limits := core.DefaultRuntimeLimits()
	limits.MaxCheckJobs = 1
	s.SetRuntimeLimits(limits)
	op, _, e := s.CreateCheck(ctx, principal("a"), checkResource(), core.CheckCommand{}, cfg("a"), "first")
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.CreateCheck(ctx, principal("a"), checkResource(), core.CheckCommand{}, cfg("a"), "second"); core.AsError(e).HTTPStatus != 429 {
		t.Fatal(e)
	}
	if _, _, e = s.CreateCheck(ctx, principal("b"), checkResource(), core.CheckCommand{}, cfg("a"), "cross"); core.AsError(e).HTTPStatus != 404 {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		job, e := s.ClaimCheck(ctx, "interrupted", 10*time.Millisecond)
		if e != nil || job == nil {
			t.Fatal(job, e)
		}
		time.Sleep(15 * time.Millisecond)
	}
	if job, e := s.ClaimCheck(ctx, "exhausted", time.Second); e != nil || job != nil {
		t.Fatal(job, e)
	}
	saved, e := s.GetOperation(ctx, "a", op.ID)
	if e != nil || saved.Status != "failed" || saved.Error.Code != "CHECK_RECOVERY_EXHAUSTED" {
		t.Fatal(saved, e)
	}
}

func TestStaleCheckCannotPublishCapabilityCache(t *testing.T) {
	s, _ := setup(t)
	p := principal("a")
	op, _, e := s.CreateCheck(ctx, p, checkResource(), core.CheckCommand{}, cfg("a"), "probe")
	if e != nil {
		t.Fatal(e)
	}
	first, e := s.ClaimCheck(ctx, "old", 10*time.Millisecond)
	if e != nil || first == nil {
		t.Fatal(e)
	}
	time.Sleep(15 * time.Millisecond)
	fresh, e := s.ClaimCheck(ctx, "new", time.Second)
	if e != nil || fresh == nil {
		t.Fatal(e)
	}
	cache := core.CapabilityCache{TenantID: "a", Kind: first.Resource.Kind, ResourceID: first.Resource.ID, ResourceRevision: first.Resource.RevisionID, Data: []byte(`[]`), DiscoveredAt: time.Now().UTC()}
	if e = s.PutCheckCapabilityCache(ctx, *first, cache); e != core.ErrLeaseLost {
		t.Fatal("stale worker published", op, e)
	}
	if e = s.PutCheckCapabilityCache(ctx, *fresh, cache); e != nil {
		t.Fatal(e)
	}
}
