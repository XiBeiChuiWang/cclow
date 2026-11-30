package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) SetRuntimeLimits(l core.RuntimeLimits) {
	copy := l.WithDefaults()
	s.limits.Store(&copy)
}
func (s *Store) RuntimeLimits() core.RuntimeLimits {
	if l := s.limits.Load(); l != nil {
		return *l
	}
	return core.DefaultRuntimeLimits()
}
func lockAdmission(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO runtime_admission(id) VALUES(1) ON DUPLICATE KEY UPDATE id=VALUES(id)")
	return err
}
func (s *Store) tenantLimitsTx(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, tenant string) (core.RuntimeLimits, error) {
	var raw []byte
	e := q.QueryRowContext(ctx, "SELECT data FROM control_resources WHERE tenant_id=? AND kind='tenant' AND id=?", tenant, tenant).Scan(&raw)
	if e == sql.ErrNoRows {
		return s.RuntimeLimits(), nil
	}
	if e != nil {
		return core.RuntimeLimits{}, e
	}
	var r core.ControlResource
	if e = json.Unmarshal(raw, &r); e != nil {
		return core.RuntimeLimits{}, e
	}
	var body struct {
		Limits core.TenantLimits `json:"limits"`
	}
	if e = json.Unmarshal(r.Body, &body); e != nil {
		return core.RuntimeLimits{}, e
	}
	return body.Limits.Effective(s.RuntimeLimits())
}
func (s *Store) TenantRuntimeLimits(ctx context.Context, tenant string) (core.RuntimeLimits, error) {
	return s.tenantLimitsTx(ctx, s.db, tenant)
}
func (s *Store) admitRun(ctx context.Context, tx *sql.Tx, tenant, binding string) error {
	if e := lockAdmission(ctx, tx); e != nil {
		return e
	}
	limits, e := s.tenantLimitsTx(ctx, tx, tenant)
	if e != nil {
		return e
	}
	var total, local int
	if e = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(tenant_id=?),0) FROM runs WHERE status='queued'", tenant).Scan(&total, &local); e != nil {
		return e
	}
	if total >= s.RuntimeLimits().MaxQueuedRuns || local >= limits.MaxQueuedRuns {
		return core.Capacity("RUN_QUEUE_FULL")
	}
	var raw []byte
	e = tx.QueryRowContext(ctx, "SELECT data FROM control_resources WHERE tenant_id=? AND kind='tenant' AND id=?", tenant, tenant).Scan(&raw)
	if e == nil {
		var r core.ControlResource
		json.Unmarshal(raw, &r)
		var status struct {
			Enabled *bool `json:"enabled"`
		}
		json.Unmarshal(r.Body, &status)
		if status.Enabled != nil && !*status.Enabled {
			return core.Conflict("TENANT_DISABLED", "tenant is disabled")
		}
	} else if e != sql.ErrNoRows {
		return e
	}
	if binding != "" {
		var raw []byte
		e = tx.QueryRowContext(ctx, "SELECT data FROM control_resources WHERE tenant_id=? AND kind='channel-bindings' AND id=?", tenant, binding).Scan(&raw)
		if e == nil {
			var r core.ControlResource
			if e = json.Unmarshal(raw, &r); e != nil {
				return e
			}
			var b struct {
				Disabled bool `json:"disabled"`
			}
			if e = json.Unmarshal(r.Body, &b); e != nil {
				return e
			}
			if r.Retired || b.Disabled {
				return core.Conflict("BINDING_DISABLED", "binding is disabled")
			}
		} else if e != sql.ErrNoRows {
			return e
		}
	}
	return nil
}
