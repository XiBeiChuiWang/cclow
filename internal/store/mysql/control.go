package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) GetResource(ctx context.Context, tenant, kind, id string) (core.ControlResource, error) {
	var r core.ControlResource
	var b []byte
	e := s.db.QueryRowContext(ctx, "SELECT data FROM control_resources WHERE tenant_id=? AND kind=? AND id=?", tenant, kind, id).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return r, core.NotFound()
	}
	if e == nil {
		e = json.Unmarshal(b, &r)
	}
	return r, e
}
func (s *Store) GetPrivateResource(ctx context.Context, tenant, kind, id string) (core.ControlResource, []byte, error) {
	var r core.ControlResource
	var b, p []byte
	e := s.db.QueryRowContext(ctx, "SELECT data,private_value FROM control_resources WHERE tenant_id=? AND kind=? AND id=?", tenant, kind, id).Scan(&b, &p)
	if errors.Is(e, sql.ErrNoRows) {
		return r, nil, core.NotFound()
	}
	if e == nil {
		e = json.Unmarshal(b, &r)
	}
	return r, p, e
}
func listControl(ctx context.Context, q queryer, tenant string) ([]core.ControlResource, error) {
	rows, e := q.QueryContext(ctx, "SELECT data FROM control_resources WHERE tenant_id=? ORDER BY kind,id", tenant)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.ControlResource{}
	for rows.Next() {
		var b []byte
		var r core.ControlResource
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &r); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Store) ListResources(ctx context.Context, tenant string) ([]core.ControlResource, error) {
	return listControl(ctx, s.db, tenant)
}
func (s *Store) ControlTenantIDs(ctx context.Context) ([]string, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT tenant_id FROM control_resources WHERE kind='tenant' AND id=tenant_id ORDER BY tenant_id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
func (s *Store) MutateResource(ctx context.Context, p core.Principal, m core.ResourceMutation) (core.ControlResource, bool, error) {
	var result core.ControlResource
	replay := false
	hash := m.RequestHash
	var e error
	if len(hash) == 0 {
		hash, e = fingerprint(struct {
			Kind, ID string
			Body     json.RawMessage
			Version  int64
			Retired  bool
		}{m.Kind, m.ID, m.Body, m.ExpectedVersion, m.Retired})
		if e != nil {
			return result, false, e
		}
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		if e := lockControl(ctx, tx); e != nil {
			return e
		}

		if _, e := tx.ExecContext(ctx, "INSERT IGNORE INTO control_tenant_locks(tenant_id) VALUES (?)", p.TenantID); e != nil {
			return e
		}
		var locked string
		if e := tx.QueryRowContext(ctx, "SELECT tenant_id FROM control_tenant_locks WHERE tenant_id=? FOR UPDATE", p.TenantID).Scan(&locked); e != nil {
			return e
		}
		cached, e := s.reserveKey(ctx, tx, p, "control:"+m.Kind+":"+m.ID, m.Key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &result)
		}
		var raw []byte
		var old core.ControlResource
		e = tx.QueryRowContext(ctx, "SELECT data FROM control_resources WHERE tenant_id=? AND kind=? AND id=? FOR UPDATE", p.TenantID, m.Kind, m.ID).Scan(&raw)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		exists := e == nil
		if exists {
			if e = json.Unmarshal(raw, &old); e != nil {
				return e
			}
		}
		if m.ExpectedVersion == 0 && exists {
			return core.Conflict("RESOURCE_EXISTS", "resource already exists")
		}
		if m.ExpectedVersion > 0 && (!exists || old.Version != m.ExpectedVersion) {
			return core.Precondition(false)
		}
		at := now()
		result = core.ControlResource{Scope: core.ScopeProject, TenantID: p.TenantID, Kind: m.Kind, ID: m.ID, RevisionID: core.NewID("rev"), Version: old.Version + 1, Body: m.Body, Retired: m.Retired, CreatedAt: old.CreatedAt, UpdatedAt: at}
		if !exists {
			result.CreatedAt = at
		}
		var initial *core.ControlResource
		if !exists && m.Kind == "tenant" && len(m.DefaultEnvironment) > 0 {
			var previous int
			if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM control_resources WHERE tenant_id=? AND kind='environments' AND id='default'", p.TenantID).Scan(&previous); e != nil {
				return e
			}
			if previous == 0 {
				initial = &core.ControlResource{Scope: core.ScopeProject, TenantID: p.TenantID, Kind: "environments", ID: "default", RevisionID: core.NewID("rev"), Version: 1, Body: m.DefaultEnvironment, CreatedAt: at, UpdatedAt: at}
			}
		}
		if m.Validate != nil {
			all, e := listControl(ctx, tx, p.TenantID)
			if e != nil {
				return e
			}
			replaced := false
			for i, r := range all {
				if r.Kind == m.Kind && r.ID == m.ID {
					all[i] = result
					replaced = true
				}
			}
			if !replaced {
				all = append(all, result)
			}
			if initial != nil {
				all = append(all, *initial)
			}
			if e = m.Validate(ctx, all); e != nil {
				return e
			}
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO control_resources(tenant_id,kind,id,version,data,private_value) VALUES (?,?,?,?,?,?) ON DUPLICATE KEY UPDATE version=VALUES(version),data=VALUES(data),private_value=VALUES(private_value)", p.TenantID, m.Kind, m.ID, result.Version, jsonData(result), m.Private)
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO control_revisions(tenant_id,id,kind,resource_id,version,data,private_value) VALUES (?,?,?,?,?,?,?)", p.TenantID, result.RevisionID, m.Kind, m.ID, result.Version, jsonData(result), m.Private)
		if e != nil {
			return e
		}
		if initial != nil {
			data := jsonData(*initial)
			if _, e = tx.ExecContext(ctx, "INSERT INTO control_resources(tenant_id,kind,id,version,data) VALUES(?,?,?,?,?)", p.TenantID, initial.Kind, initial.ID, initial.Version, data); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO control_revisions(tenant_id,id,kind,resource_id,version,data) VALUES(?,?,?,?,?,?)", p.TenantID, initial.RevisionID, initial.Kind, initial.ID, initial.Version, data); e != nil {
				return e
			}
		}
		if e = s.applyResourceStop(ctx, tx, p, result); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "control:"+m.Kind+":"+m.ID, m.Key, result)
	})
	return result, replay, e
}
func (s *Store) ListResourceRevisions(ctx context.Context, tenant, kind, id string) ([]core.ControlResource, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM control_revisions WHERE tenant_id=? AND (?='' OR kind=?) AND (?='' OR resource_id=?) ORDER BY kind,resource_id,version", tenant, kind, kind, id, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.ControlResource{}
	for rows.Next() {
		var b []byte
		var r core.ControlResource
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &r); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) TenantEnabled(ctx context.Context, tenant string) (bool, error) {
	r, e := s.GetResource(ctx, tenant, "tenant", tenant)
	if core.AsError(e).HTTPStatus == 404 {
		return true, nil
	}
	if e != nil {
		return false, e
	}
	var b struct {
		Enabled *bool `json:"enabled"`
	}
	if e = json.Unmarshal(r.Body, &b); e != nil {
		return false, e
	}
	return !r.Retired && (b.Enabled == nil || *b.Enabled), nil
}

// Configuration stop and cancellation intents share one commit, including delivery outbox facts.
func (s *Store) applyResourceStop(ctx context.Context, tx *sql.Tx, p core.Principal, r core.ControlResource) error {
	if r.Kind != "tenant" && r.Kind != "channel-bindings" {
		return nil
	}
	var body struct {
		Enabled  *bool `json:"enabled"`
		Disabled bool  `json:"disabled"`
	}
	if e := json.Unmarshal(r.Body, &body); e != nil {
		return e
	}
	stopped := r.Retired || r.Kind == "tenant" && body.Enabled != nil && !*body.Enabled || r.Kind == "channel-bindings" && body.Disabled
	if !stopped {
		return nil
	}
	if e := lockAdmission(ctx, tx); e != nil {
		return e
	}
	query := "SELECT id FROM runs WHERE tenant_id=? AND status NOT IN ('succeeded','failed','canceled')"
	args := []any{r.TenantID}
	if r.Kind == "channel-bindings" {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.binding_id'))=?"
		args = append(args, r.ID)
	}
	query += " ORDER BY conversation_id,order_id"
	rows, e := tx.QueryContext(ctx, query, args...)
	if e != nil {
		return e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	p.AllowedAgentIDs = nil
	for _, id := range ids {
		if _, e = s.requestCancelInTx(ctx, tx, p, id); e != nil {
			return e
		}
	}
	return nil
}
