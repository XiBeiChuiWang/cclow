package mysql_test

import (
	"database/sql"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"testing"
	"time"
)

func TestFeishuConnectionLeaseIsExclusiveFencedAndDurable(t *testing.T) {
	s, dsn := setup(t)
	lease, e := s.AcquireFeishuConnection(ctx, "a", "bot", "app", "first", time.Minute)
	if e != nil || lease == nil {
		t.Fatal(lease, e)
	}
	if other, e := s.AcquireFeishuConnection(ctx, "a", "bot", "app", "second", time.Minute); e != nil || other != nil {
		t.Fatal(other, e)
	}
	if e = s.SetFeishuConnectionStatus(ctx, *lease, "connected", ""); e != nil {
		t.Fatal(e)
	}
	if _, e = s.FeishuConnectionStatus(ctx, "b", "bot"); core.AsError(e).HTTPStatus != 404 {
		t.Fatal(e)
	}
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("UPDATE feishu_connections SET lease_until=DATE_SUB(UTC_TIMESTAMP(6),INTERVAL 1 SECOND)"); e != nil {
		t.Fatal(e)
	}
	next, e := s.AcquireFeishuConnection(ctx, "a", "bot", "app", "second", time.Minute)
	if e != nil || next == nil || next.Epoch <= lease.Epoch {
		t.Fatal(next, e)
	}
	called := false
	if e = s.WithFeishuConnectionLease(ctx, *lease, func() error { called = true; return nil }); e != core.ErrLeaseLost || called {
		t.Fatal(called, e)
	}
	if e = s.RenewFeishuConnection(ctx, *lease, time.Minute); e != core.ErrLeaseLost {
		t.Fatal(e)
	}
	if e = s.ReleaseFeishuConnection(ctx, *lease, "disabled"); e != core.ErrLeaseLost {
		t.Fatal(e)
	}
	if e = s.WithFeishuConnectionLease(ctx, *next, func() error { called = true; return nil }); e != nil || !called {
		t.Fatal(called, e)
	}
	status, e := s.FeishuConnectionStatus(ctx, "a", "bot")
	if e != nil || status.LastEventAt == nil {
		t.Fatal(status, e)
	}
	if e = s.ReleaseFeishuConnection(ctx, *next, "disabled"); e != nil {
		t.Fatal(e)
	}
	if again, e := s.AcquireFeishuConnection(ctx, "a", "bot", "app", "third", time.Minute); e != nil || again == nil {
		t.Fatal(again, e)
	}
}

func TestFeishuReleasedErrorPreservesDiagnosticCode(t *testing.T) {
	s, _ := setup(t)
	lease, err := s.AcquireFeishuConnection(ctx, "a", "bot", "app", "owner", time.Minute)
	if err != nil || lease == nil {
		t.Fatal(lease, err)
	}
	if err = s.SetFeishuConnectionStatus(ctx, *lease, "error", "BOT_IDENTITY_UNAVAILABLE"); err != nil {
		t.Fatal(err)
	}
	if err = s.ReleaseFeishuConnection(ctx, *lease, "error"); err != nil {
		t.Fatal(err)
	}
	state, err := s.FeishuConnectionStatus(ctx, "a", "bot")
	if err != nil || state.Status != "error" || state.ErrorCode != "BOT_IDENTITY_UNAVAILABLE" {
		t.Fatal("real connection error was masked as lease expiration", state, err)
	}
}

func TestFeishuAbandonedOwnerStillReportsExpiredLease(t *testing.T) {
	s, dsn := setup(t)
	lease, err := s.AcquireFeishuConnection(ctx, "a", "bot", "app", "owner", time.Minute)
	if err != nil || lease == nil {
		t.Fatal(lease, err)
	}
	if err = s.SetFeishuConnectionStatus(ctx, *lease, "connected", ""); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE feishu_connections SET lease_until=DATE_SUB(UTC_TIMESTAMP(6),INTERVAL 1 SECOND)"); err != nil {
		t.Fatal(err)
	}
	state, err := s.FeishuConnectionStatus(ctx, "a", "bot")
	if err != nil || state.Status != "disconnected" || state.ErrorCode != "LEASE_EXPIRED" {
		t.Fatal(state, err)
	}
}
