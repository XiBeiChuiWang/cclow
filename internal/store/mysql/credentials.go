package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"time"
)

func readCredential(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, tenant, id string, lock bool) (core.AccessCredential, error) {
	var k core.AccessCredential
	var b []byte
	sqlText := "SELECT data,digest,private_value FROM access_credentials WHERE tenant_id=? AND id=?"
	if lock {
		sqlText += " FOR UPDATE"
	}
	e := q.QueryRowContext(ctx, sqlText, tenant, id).Scan(&b, &k.Digest, &k.Cipher)
	if errors.Is(e, sql.ErrNoRows) {
		return k, core.NotFound()
	}
	if e == nil {
		e = json.Unmarshal(b, &k)
	}
	return k, e
}
func (s *Store) GetCredential(ctx context.Context, tenant, id string) (core.AccessCredential, error) {
	return readCredential(ctx, s.db, tenant, id, false)
}
func (s *Store) ListCredentials(ctx context.Context, tenant string) ([]core.AccessCredential, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM access_credentials WHERE tenant_id=? ORDER BY id", tenant)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.AccessCredential{}
	for rows.Next() {
		var raw []byte
		var k core.AccessCredential
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &k); e != nil {
			return nil, e
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
func (s *Store) IssueCredential(ctx context.Context, p core.Principal, k core.AccessCredential, key string, requestHash []byte, rotate string, grace time.Duration) (core.AccessCredential, bool, error) {
	var out core.AccessCredential
	requestHash = digest(string(requestHash))
	replay := false
	if k.TenantID != p.TenantID || k.SubjectID == "" || len(k.Digest) != 32 || (k.Purpose != core.PurposeAppRuntime || k.AllowedBindingIDs != nil) || grace < 0 || grace > 24*time.Hour {
		return out, false, core.Invalid("INVALID_CREDENTIAL", "invalid credential identity or purpose")
	}
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "issue-credential:"+rotate, key, requestHash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			if e = json.Unmarshal(cached, &out); e != nil {
				return e
			}
			out, e = readCredential(ctx, tx, p.TenantID, out.ID, false)
			return e
		}
		if rotate != "" {
			old, e := readCredential(ctx, tx, p.TenantID, rotate, true)
			if e != nil {
				return e
			}
			if old.RevokedAt != nil || old.ExpiresAt != nil && !old.ExpiresAt.After(now()) {
				return core.Conflict("CREDENTIAL_INACTIVE", "credential is no longer active")
			}
			if old.SubjectID != k.SubjectID || old.Purpose != k.Purpose {
				return core.Invalid("INVALID_ROTATION", "rotation cannot change subject or purpose")
			}
			expiry := now().Add(grace)
			if old.ExpiresAt == nil || old.ExpiresAt.After(expiry) {
				old.ExpiresAt = &expiry
			}
			if _, e = tx.ExecContext(ctx, "UPDATE access_credentials SET data=? WHERE tenant_id=? AND id=?", jsonData(old), p.TenantID, old.ID); e != nil {
				return e
			}
			k.RotatedFrom = old.ID
		}
		k.CreatedAt = now()
		out = k
		_, e = tx.ExecContext(ctx, "INSERT INTO access_credentials(tenant_id,id,digest,data,private_value) VALUES(?,?,?,?,?)", k.TenantID, k.ID, k.Digest, jsonData(k), k.Cipher)
		if e != nil {
			return retryConcurrentInsert(e)
		}
		return saveKey(ctx, tx, p, "issue-credential:"+rotate, key, out)
	})
	return out, replay, e
}
func (s *Store) RevokeCredential(ctx context.Context, tenant, id string) (core.AccessCredential, error) {
	var out core.AccessCredential
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		var e error
		out, e = readCredential(ctx, tx, tenant, id, true)
		if e != nil {
			return e
		}
		if out.RevokedAt != nil {
			return nil
		}
		at := now()
		out.RevokedAt = &at
		_, e = tx.ExecContext(ctx, "UPDATE access_credentials SET data=? WHERE tenant_id=? AND id=?", jsonData(out), tenant, id)
		return e
	})
	return out, e
}
func (s *Store) ResolveCredentialDigest(ctx context.Context, digest []byte) (core.AccessCredential, error) {
	var out core.AccessCredential
	var raw []byte
	e := s.db.QueryRowContext(ctx, "SELECT data FROM access_credentials WHERE digest=?", digest).Scan(&raw)
	if errors.Is(e, sql.ErrNoRows) {
		return out, core.Unauthorized()
	}
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &out); e != nil {
		return out, e
	}
	if out.Purpose != core.PurposeAppRuntime || out.AllowedBindingIDs != nil {
		return core.AccessCredential{}, &core.Error{Code: "CREDENTIAL_MIGRATION_REQUIRED", Message: "credential requires administrator migration", HTTPStatus: 401}
	}
	if out.RevokedAt != nil || out.ExpiresAt != nil && !out.ExpiresAt.After(now()) {
		return core.AccessCredential{}, core.Unauthorized()
	}
	enabled, e := s.TenantEnabled(ctx, out.TenantID)
	if e != nil {
		return out, e
	}
	if !enabled {
		return core.AccessCredential{}, core.Unauthorized()
	}
	return out, nil
}

// Bootstrap credentials are inserted once; restart never clears revocation or expiry.
func (s *Store) EnsureCredential(ctx context.Context, k core.AccessCredential) error {
	k.CreatedAt = now()
	_, e := s.db.ExecContext(ctx, "INSERT IGNORE INTO access_credentials(tenant_id,id,digest,data) VALUES(?,?,?,?)", k.TenantID, k.ID, k.Digest, jsonData(k))
	return e
}
