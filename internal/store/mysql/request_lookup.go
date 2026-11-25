package mysql

import (
	"context"
	"database/sql"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

// LookupRequest checks an authenticated command before preprocessing dependent on
// mutable resources. New commands still reserve identity and CAS in their write transaction.
func (s *Store) LookupRequest(ctx context.Context, p core.Principal, operation, key string, hash []byte) ([]byte, bool, error) {
	if p.TenantID == "" || p.SubjectID == "" || p.SubjectType == "" || key == "" || len(key) > 256 {
		return nil, false, core.Invalid("INVALID_IDEMPOTENCY_KEY", "valid identity and idempotency key required")
	}
	var old, response []byte
	e := s.db.QueryRowContext(ctx, "SELECT payload_hash,response FROM request_keys WHERE tenant_id=? AND subject_hash=? AND operation=? AND request_hash=?", p.TenantID, digest(p.SubjectType+":"+p.SubjectID), operation, digest(key)).Scan(&old, &response)
	if e == sql.ErrNoRows {
		return nil, false, nil
	}
	if e != nil {
		return nil, false, e
	}
	if !same(old, hash) {
		return nil, false, core.Conflict("IDEMPOTENCY_CONFLICT", "same request key was used for different input")
	}
	return response, len(response) > 0, nil
}
