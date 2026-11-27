package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"time"
)

func (s *Store) AcquireFeishuConnection(ctx context.Context, tenant, binding, app, owner string, ttl time.Duration) (*core.FeishuConnectionLease, error) {
	if tenant == "" || binding == "" || app == "" || owner == "" || ttl <= 0 {
		return nil, core.Invalid("INVALID_FEISHU_LEASE", "connection identity and positive lease duration required")
	}
	var result *core.FeishuConnectionLease
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		result = nil
		at := now()
		initial := core.FeishuConnectionStatus{TenantID: tenant, BindingID: binding, AppID: app, Mode: "websocket", Status: "connecting", UpdatedAt: at}
		if _, e := tx.ExecContext(ctx, "INSERT IGNORE INTO feishu_connections(app_hash,tenant_id,binding_id,lease_owner,lease_until,epoch,data) VALUES(?,?,?,'',?,0,?)", digest(app), tenant, binding, at, jsonData(initial)); e != nil {
			return e
		}
		var currentOwner string
		var until time.Time
		var epoch int64
		if e := tx.QueryRowContext(ctx, "SELECT lease_owner,lease_until,epoch FROM feishu_connections WHERE app_hash=? FOR UPDATE", digest(app)).Scan(&currentOwner, &until, &epoch); e != nil {
			return e
		}
		if until.After(at) {
			return nil
		}
		lease := core.FeishuConnectionLease{TenantID: tenant, BindingID: binding, AppID: app, Owner: owner, Epoch: epoch + 1, Until: at.Add(ttl)}
		if _, e := tx.ExecContext(ctx, "UPDATE feishu_connections SET tenant_id=?,binding_id=?,lease_owner=?,lease_until=?,epoch=?,data=? WHERE app_hash=?", tenant, binding, owner, lease.Until, lease.Epoch, jsonData(initial), digest(app)); e != nil {
			return e
		}
		result = &lease
		return nil
	})
	return result, e
}
func feishuLease(ctx context.Context, tx *sql.Tx, l core.FeishuConnectionLease, allowExpired bool) (core.FeishuConnectionStatus, error) {
	var status core.FeishuConnectionStatus
	var raw []byte
	var tenant, binding, owner string
	var epoch int64
	var until time.Time
	e := tx.QueryRowContext(ctx, "SELECT tenant_id,binding_id,lease_owner,epoch,lease_until,data FROM feishu_connections WHERE app_hash=? FOR UPDATE", digest(l.AppID)).Scan(&tenant, &binding, &owner, &epoch, &until, &raw)
	if e != nil {
		return status, noRows(e)
	}
	if tenant != l.TenantID || binding != l.BindingID || owner != l.Owner || epoch != l.Epoch || !allowExpired && !until.After(now()) {
		return status, core.ErrLeaseLost
	}
	e = json.Unmarshal(raw, &status)
	return status, e
}
func (s *Store) RenewFeishuConnection(ctx context.Context, l core.FeishuConnectionLease, ttl time.Duration) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		if _, e := feishuLease(ctx, tx, l, false); e != nil {
			return e
		}
		_, e := tx.ExecContext(ctx, "UPDATE feishu_connections SET lease_until=? WHERE app_hash=?", now().Add(ttl), digest(l.AppID))
		return e
	})
}
func (s *Store) SetFeishuConnectionStatus(ctx context.Context, l core.FeishuConnectionLease, state, code string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		status, e := feishuLease(ctx, tx, l, false)
		if e != nil {
			return e
		}
		status.Status = state
		status.ErrorCode = code
		status.UpdatedAt = now()
		_, e = tx.ExecContext(ctx, "UPDATE feishu_connections SET data=? WHERE app_hash=?", jsonData(status), digest(l.AppID))
		return e
	})
}
func (s *Store) ReleaseFeishuConnection(ctx context.Context, l core.FeishuConnectionLease, state string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		status, e := feishuLease(ctx, tx, l, true)
		if e != nil {
			return e
		}
		status.Status = state
		status.UpdatedAt = now()
		_, e = tx.ExecContext(ctx, "UPDATE feishu_connections SET lease_owner='',lease_until=?,data=? WHERE app_hash=?", now(), jsonData(status), digest(l.AppID))
		return e
	})
}

// WithFeishuConnectionLease fences the short durable queue acceptance against
// takeover. accept must use the existing message idempotency keys and no network
// business calls; transaction contention can retry this callback.
func (s *Store) WithFeishuConnectionLease(ctx context.Context, l core.FeishuConnectionLease, accept func() error) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		status, e := feishuLease(ctx, tx, l, false)
		if e != nil {
			return e
		}
		if e = accept(); e != nil {
			return e
		}
		at := now()
		status.LastEventAt = &at
		status.UpdatedAt = at
		_, e = tx.ExecContext(ctx, "UPDATE feishu_connections SET data=? WHERE app_hash=?", jsonData(status), digest(l.AppID))
		return e
	})
}
func (s *Store) FeishuConnectionStatus(ctx context.Context, tenant, binding string) (core.FeishuConnectionStatus, error) {
	var out core.FeishuConnectionStatus
	var raw []byte
	var until time.Time
	var owner string
	e := s.db.QueryRowContext(ctx, "SELECT data,lease_until,lease_owner FROM feishu_connections WHERE tenant_id=? AND binding_id=? ORDER BY lease_until DESC LIMIT 1", tenant, binding).Scan(&raw, &until, &owner)
	if e != nil {
		return out, noRows(e)
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	// Released failures deliberately expire their lease. Preserve their real
	// diagnostic instead of presenting them as an abandoned connection owner.
	if owner != "" && !until.After(now()) && out.Status != "disabled" && out.Status != "disconnected" {
		out.Status = "disconnected"
		out.ErrorCode = "LEASE_EXPIRED"
	}
	return out, nil
}
