package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) GetPlatformResource(ctx context.Context, kind, id string) (core.ControlResource, error) {
	r, _, e := s.GetPrivatePlatformResource(ctx, kind, id)
	return r, e
}
func (s *Store) GetPrivatePlatformResource(ctx context.Context, kind, id string) (core.ControlResource, []byte, error) {
	var record core.ControlResource
	var raw, cipher []byte
	e := s.db.QueryRowContext(ctx, "SELECT data,private_value FROM platform_resources WHERE kind=? AND id=?", kind, id).Scan(&raw, &cipher)
	if e != nil {
		return record, nil, noRows(e)
	}
	e = json.Unmarshal(raw, &record)
	return record, cipher, e
}
func (s *Store) GetPrivatePlatformRevision(ctx context.Context, kind, id, revision string) (core.ControlResource, []byte, error) {
	return getPrivatePlatformRevision(ctx, s.db.QueryRowContext, kind, id, revision)
}
func getPrivatePlatformRevision(ctx context.Context, queryRow func(context.Context, string, ...any) *sql.Row, kind, id, revision string) (core.ControlResource, []byte, error) {
	var record core.ControlResource
	var raw, cipher []byte
	e := queryRow(ctx, "SELECT data,private_value FROM platform_revisions WHERE kind=? AND resource_id=? AND id=?", kind, id, revision).Scan(&raw, &cipher)
	if e != nil {
		return record, nil, noRows(e)
	}
	e = json.Unmarshal(raw, &record)
	return record, cipher, e
}
func (s *Store) GetPrivateResourceRevision(ctx context.Context, tenant, kind, id, revision string) (core.ControlResource, []byte, error) {
	var record core.ControlResource
	var raw, cipher []byte
	e := s.db.QueryRowContext(ctx, "SELECT data,private_value FROM control_revisions WHERE tenant_id=? AND kind=? AND resource_id=? AND id=?", tenant, kind, id, revision).Scan(&raw, &cipher)
	if e != nil {
		return record, nil, noRows(e)
	}
	e = json.Unmarshal(raw, &record)
	return record, cipher, e
}
func listPlatform(ctx context.Context, q queryer) ([]core.ControlResource, error) {
	rows, e := q.QueryContext(ctx, "SELECT data FROM platform_resources ORDER BY kind,id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.ControlResource{}
	for rows.Next() {
		var raw []byte
		var r core.ControlResource
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &r); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) ListPlatformResources(ctx context.Context) ([]core.ControlResource, error) {
	return listPlatform(ctx, s.db)
}

// ConfigurationSnapshot reads both scopes in one consistent MySQL snapshot.
// A public model cannot disappear between reading a project reference and its target.
func (s *Store) ConfigurationSnapshot(ctx context.Context) (map[string][]core.ControlResource, []core.ControlResource, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return nil, nil, e
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, "SELECT data FROM control_resources ORDER BY tenant_id,kind,id")
	if e != nil {
		return nil, nil, e
	}
	projects := map[string][]core.ControlResource{}
	for rows.Next() {
		var raw []byte
		var r core.ControlResource
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return nil, nil, e
		}
		if e = json.Unmarshal(raw, &r); e != nil {
			rows.Close()
			return nil, nil, e
		}
		projects[r.TenantID] = append(projects[r.TenantID], r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, nil, e
	}
	platform, e := listPlatform(ctx, tx)
	if e != nil {
		return nil, nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, nil, e
	}
	return projects, platform, nil
}

// PlatformRevisionLookup reads historical revisions within a configuration mutation transaction.
type PlatformRevisionLookup func(kind, id, revision string) (core.ControlResource, error)

func (s *Store) MutatePlatformResource(ctx context.Context, p core.Principal, m core.ResourceMutation, validate func(context.Context, []core.ControlResource, PlatformRevisionLookup) error) (core.ControlResource, bool, error) {
	var out core.ControlResource
	replay := false
	if !p.IsAdmin() || (m.Kind != "model-profiles" && m.Kind != "secrets" && m.Kind != "skills" && m.Kind != "skill-groups") {
		return out, false, core.Forbidden()
	}
	if m.Key == "" || len(m.Key) > 256 {
		return out, false, core.Invalid("INVALID_IDEMPOTENCY_KEY", "valid idempotency key required")
	}
	payload := m.RequestHash
	if len(payload) == 0 {
		var e error
		payload, e = fingerprint(struct {
			Kind, ID string
			Body     json.RawMessage
			Version  int64
			Retired  bool
		}{m.Kind, m.ID, m.Body, m.ExpectedVersion, m.Retired})
		if e != nil {
			return out, false, e
		}
	}
	operation := "control:" + m.Kind + ":" + m.ID
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		if e := lockControl(ctx, tx); e != nil {
			return e
		}
		subject, key := digest(p.SubjectKey()), digest(m.Key)
		if _, e := tx.ExecContext(ctx, "INSERT INTO platform_request_keys(subject_hash,operation,request_hash,payload_hash,created_at) VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE request_hash=request_hash", subject, operation, key, payload, now()); e != nil {
			return e
		}
		var stored, response []byte
		if e := tx.QueryRowContext(ctx, "SELECT payload_hash,response FROM platform_request_keys WHERE subject_hash=? AND operation=? AND request_hash=? FOR UPDATE", subject, operation, key).Scan(&stored, &response); e != nil {
			return e
		}
		if !same(stored, payload) {
			return core.Conflict("IDEMPOTENCY_CONFLICT", "request key was reused with different input")
		}
		if len(response) > 0 {
			replay = true
			return json.Unmarshal(response, &out)
		}
		var raw []byte
		var old core.ControlResource
		e := tx.QueryRowContext(ctx, "SELECT data FROM platform_resources WHERE kind=? AND id=? FOR UPDATE", m.Kind, m.ID).Scan(&raw)
		exists := e == nil
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if exists {
			if e = json.Unmarshal(raw, &old); e != nil {
				return e
			}
		}
		if m.ExpectedVersion == 0 && exists {
			return core.Conflict("RESOURCE_EXISTS", "platform resource already exists")
		}
		if m.ExpectedVersion > 0 && (!exists || old.Version != m.ExpectedVersion) {
			return core.Precondition(false)
		}
		out = core.ControlResource{Scope: core.ScopePlatform, Kind: m.Kind, ID: m.ID, RevisionID: core.NewID("rev"), Version: old.Version + 1, Body: m.Body, Retired: m.Retired, CreatedAt: old.CreatedAt, UpdatedAt: now()}
		if !exists {
			out.CreatedAt = out.UpdatedAt
		}
		if validate != nil {
			all, e := listPlatform(ctx, tx)
			if e != nil {
				return e
			}
			found := false
			for i, r := range all {
				if r.Kind == m.Kind && r.ID == m.ID {
					all[i] = out
					found = true
					break
				}
			}
			if !found {
				all = append(all, out)
			}
			lookupRevision := func(kind, id, revision string) (core.ControlResource, error) {
				resource, _, err := getPrivatePlatformRevision(ctx, tx.QueryRowContext, kind, id, revision)
				return resource, err
			}
			if e = validate(ctx, all, lookupRevision); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO platform_resources(kind,id,version,data,private_value) VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE version=VALUES(version),data=VALUES(data),private_value=VALUES(private_value)", m.Kind, m.ID, out.Version, jsonData(out), m.Private); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO platform_revisions(id,kind,resource_id,version,data,private_value) VALUES(?,?,?,?,?,?)", out.RevisionID, m.Kind, m.ID, out.Version, jsonData(out), m.Private); e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "UPDATE platform_request_keys SET response=? WHERE subject_hash=? AND operation=? AND request_hash=?", jsonData(out), subject, operation, key)
		return e
	})
	return out, replay, e
}

func (s *Store) LookupPlatformRequest(ctx context.Context, p core.Principal, kind, id, key string, payload []byte) (core.ControlResource, bool, error) {
	var out core.ControlResource
	var stored, raw []byte
	e := s.db.QueryRowContext(ctx, "SELECT payload_hash,response FROM platform_request_keys WHERE subject_hash=? AND operation=? AND request_hash=?", digest(p.SubjectKey()), "control:"+kind+":"+id, digest(key)).Scan(&stored, &raw)
	if errors.Is(e, sql.ErrNoRows) {
		return out, false, nil
	}
	if e != nil {
		return out, false, e
	}
	if !same(stored, payload) {
		return out, false, core.Conflict("IDEMPOTENCY_CONFLICT", "request key was reused with different input")
	}
	if len(raw) == 0 {
		return out, false, nil
	}
	e = json.Unmarshal(raw, &out)
	return out, true, e
}
