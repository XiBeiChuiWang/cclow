package mysql_test

import (
	"database/sql"
	"encoding/json"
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
