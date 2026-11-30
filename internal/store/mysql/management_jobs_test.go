package mysql_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestManagementJobsDurableScopeCancellationAndNoReplay(t *testing.T) {
	s, dsn := setup(t)
	p := principal("a")
	j, dup, e := s.CreateManagementJob(ctx, p, "cli_install", "tool", json.RawMessage(`{"x":1}`), "install")
	if e != nil || dup || j.Status != "queued" {
		t.Fatal(j, e)
	}
	again, dup, e := s.CreateManagementJob(ctx, p, "cli_install", "tool", json.RawMessage(`{"x":1}`), "install")
	if e != nil || !dup || again.ID != j.ID {
		t.Fatal(again, e)
	}
	if _, _, e = s.CreateManagementJob(ctx, p, "cli_install", "tool", json.RawMessage(`{"x":2}`), "install"); core.AsError(e).HTTPStatus != 409 {
		t.Fatal(e)
	}
	if _, e = s.GetManagementJob(ctx, "b", j.ID); core.AsError(e).HTTPStatus != 404 {
		t.Fatal(e)
	}
	claimed, e := s.ClaimManagementJob(ctx, "owner", time.Minute)
	if e != nil || claimed == nil {
		t.Fatal(claimed, e)
	}
	if e = s.AppendManagementLog(ctx, *claimed, string(make([]byte, 70000))); e != nil {
		t.Fatal(e)
	}
	expireManagementLease(t, dsn, "a", j.ID)
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if next, e := reopened.ClaimManagementJob(ctx, "new", time.Minute); e != nil || next != nil {
		t.Fatal(next, e)
	}
	saved, e := s.GetManagementJob(ctx, "a", j.ID)
	if e != nil || saved.Status != "needs_attention" || len(saved.Logs) > 65536 {
		t.Fatal(saved.Status, e)
	}
	if e = s.CompleteManagementJob(ctx, *claimed, nil, nil); e != core.ErrLeaseLost {
		t.Fatal(e)
	}
	canceled, _, e := s.CreateManagementJob(ctx, p, "skill_import", "skill", json.RawMessage(`{}`), "skill")
	if e != nil {
		t.Fatal(e)
	}
	canceled, _, e = s.CancelManagementJob(ctx, p, canceled.ID, "cancel")
	if e != nil || canceled.Status != "canceled" {
		t.Fatal(canceled, e)
	}
	if next, e := s.ClaimManagementJob(ctx, "new", time.Minute); e != nil || next != nil {
		t.Fatal(next, e)
	}
}

func TestManagementRunningCancellationAndExpiredCancelingLease(t *testing.T) {
	s, dsn := setup(t)
	p := principal("a")
	j, _, e := s.CreateManagementJob(ctx, p, "cli_login", "cli", json.RawMessage(`{}`), "login")
	if e != nil {
		t.Fatal(e)
	}
	claimed, e := s.ClaimManagementJob(ctx, "owner", time.Minute)
	if e != nil || claimed == nil {
		t.Fatal(e)
	}
	canceled, _, e := s.CancelManagementJob(ctx, p, j.ID, "cancel")
	if e != nil || canceled.Status != "canceling" {
		t.Fatal(canceled, e)
	}
	if stop, e := s.RenewManagementJob(ctx, *claimed, time.Minute); e != nil || !stop {
		t.Fatal(stop, e)
	}
	expireManagementLease(t, dsn, "a", j.ID)
	if next, e := s.ClaimManagementJob(ctx, "next", time.Minute); e != nil || next != nil {
		t.Fatal(next, e)
	}
	saved, e := s.GetManagementJob(ctx, "a", j.ID)
	if e != nil || saved.Status != "needs_attention" {
		t.Fatal(saved.Status, e)
	}
}

func TestManagementLongTargetDoesNotOverflowIdempotencyStorage(t *testing.T) {
	s, _ := setup(t)
	target := "/admin/v1/tenants/" + strings.Repeat("tenant", 16) + "/cli-bindings/" + strings.Repeat("binding", 12)
	_, _, e := s.CreateManagementJob(ctx, principal("a"), "cli_install", target, json.RawMessage(`{}`), "long")
	if e != nil {
		t.Fatal(e)
	}
}

func TestManagementPublicationFencedAgainstCancellationAndLostLease(t *testing.T) {
	s, _ := setup(t)
	p := principal("a")
	j, _, e := s.CreateManagementJob(ctx, p, "cli_install", "cli", json.RawMessage(`{}`), "fenced")
	if e != nil {
		t.Fatal(e)
	}
	lease, e := s.ClaimManagementJob(ctx, "owner", time.Minute)
	if e != nil || lease == nil {
		t.Fatal(e)
	}
	called := false
	if e = s.WithManagementPublication(ctx, *lease, func() error { called = true; return nil }); e != nil || !called {
		t.Fatal(e, called)
	}
	if _, _, e = s.CancelManagementJob(ctx, p, j.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	called = false
	if e = s.WithManagementPublication(ctx, *lease, func() error { called = true; return nil }); e == nil || called {
		t.Fatal(e, called)
	}
}

func TestManagementPublicationUnconfirmedCommitLeavesOutcomeForLeaseRecovery(t *testing.T) {
	s, dsn := setup(t)
	p := core.Principal{SubjectType: "admin", SubjectID: "operator"}
	job, _, err := s.CreateManagementJob(ctx, p, "cli_install_shared", "cli", json.RawMessage(`{}`), "install")
	if err != nil {
		t.Fatal(err)
	}
	lease, err := s.ClaimManagementJob(ctx, "owner", time.Minute)
	if err != nil || lease == nil {
		t.Fatal(lease, err)
	}
	commitCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	publications := 0
	err = s.CompleteManagementPublication(commitCtx, *lease, map[string]any{"actual_version": "1.0.100"}, func() error {
		publications++
		cancel()
		return nil
	})
	if !errors.Is(err, storemysql.ErrManagementPublicationUncertain) || publications != 1 {
		t.Fatalf("publication had an unconfirmed commit: calls=%d, err=%v", publications, err)
	}
	if state, _, err := s.CancelManagementJob(ctx, p, job.ID, "cancel-unknown"); err != nil || state.Status != "canceling" {
		t.Fatal(state, err)
	}
	expireManagementLease(t, dsn, "", job.ID)
	if next, err := s.ClaimManagementJob(ctx, "recovery", time.Minute); err != nil || next != nil {
		t.Fatal(next, err)
	}
	if state, err := s.GetManagementJob(ctx, "", job.ID); err != nil || state.Status != "needs_attention" {
		t.Fatal(state, err)
	}
}

func TestManagementLogByteCapKeepsUTF8Valid(t *testing.T) {
	s, _ := setup(t)
	job, _, e := s.CreateManagementJob(ctx, principal("a"), "cli_install", "unicode", json.RawMessage(`{}`), "unicode")
	if e != nil {
		t.Fatal(e)
	}
	lease, e := s.ClaimManagementJob(ctx, "owner", time.Minute)
	if e != nil || lease == nil {
		t.Fatal(e)
	}
	if e = s.AppendManagementLog(ctx, *lease, strings.Repeat("中", 30000)); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetManagementJob(ctx, "a", job.ID)
	if e != nil || !utf8.ValidString(saved.Logs) || len(saved.Logs) > 65536 {
		t.Fatal(len(saved.Logs), e)
	}
}

func expireManagementLease(t *testing.T, dsn, tenant, id string) {
	t.Helper()
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("UPDATE management_jobs SET lease_until=DATE_SUB(UTC_TIMESTAMP(6),INTERVAL 1 SECOND) WHERE tenant_id=? AND id=?", tenant, id); e != nil {
		t.Fatal(e)
	}
}

func TestManagementClaimsRespectTenantActiveLimitAcrossOwners(t *testing.T) {
	s, dsn := setup(t)
	limits := core.DefaultRuntimeLimits()
	limits.MaxActiveChecks = 2
	s.SetRuntimeLimits(limits)
	if _, _, e := s.MutateResource(ctx, principal("a"), core.ResourceMutation{Kind: "tenant", ID: "a", Body: json.RawMessage(`{"id":"a","limits":{"max_active_checks":1}}`), Key: "tenant-limit"}); e != nil {
		t.Fatal(e)
	}
	for _, tenant := range []string{"a", "a", "b"} {
		if _, _, e := s.CreateManagementJob(ctx, principal(tenant), "cli_install", "cli", json.RawMessage(`{}`), core.NewID("job")); e != nil {
			t.Fatal(e)
		}
	}
	first, e := s.ClaimManagementJob(ctx, "one", time.Minute)
	if e != nil || first == nil || first.TenantID != "a" {
		t.Fatal(first, e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	reopened.SetRuntimeLimits(limits)
	second, e := reopened.ClaimManagementJob(ctx, "two", time.Minute)
	if e != nil || second == nil || second.TenantID != "b" {
		t.Fatalf("tenant quota bypass: %#v %v", second, e)
	}
	if third, e := s.ClaimManagementJob(ctx, "three", time.Minute); e != nil || third != nil {
		t.Fatal(third, e)
	}
	if e := s.CompleteManagementJob(ctx, *first, nil, nil); e != nil {
		t.Fatal(e)
	}
	third, e := reopened.ClaimManagementJob(ctx, "three", time.Minute)
	if e != nil || third == nil || third.TenantID != "a" {
		t.Fatal(third, e)
	}
}

func TestManagementResultBoundsCompleteDurablyInsteadOfStrandingLease(t *testing.T) {
	for _, tc := range []struct {
		name   string
		size   int
		status string
	}{{"large-preview", 400 << 10, "succeeded"}, {"oversized-result", (8 << 20) + 1, "failed"}} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := setup(t)
			job, _, e := s.CreateManagementJob(ctx, principal("a"), "skill_import", "preview", json.RawMessage(`{}`), tc.name)
			if e != nil {
				t.Fatal(e)
			}
			lease, e := s.ClaimManagementJob(ctx, "worker", time.Minute)
			if e != nil || lease == nil {
				t.Fatal(lease, e)
			}
			if e = s.CompleteManagementJob(ctx, *lease, map[string]any{"preview": strings.Repeat("x", tc.size)}, nil); e != nil {
				t.Fatal(e)
			}
			saved, e := s.GetManagementJob(ctx, "a", job.ID)
			if e != nil || saved.Status != tc.status {
				t.Fatal(saved.Status, e)
			}
			if tc.status == "failed" && (saved.Result != nil || saved.Error == nil || saved.Error.Code != "MANAGEMENT_RESULT_TOO_LARGE") {
				t.Fatal(saved.Error)
			}
		})
	}
}
