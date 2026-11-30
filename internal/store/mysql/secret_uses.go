package mysql

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) RecordSecretUse(ctx context.Context, use core.SecretUse) error {
	use.ID = core.NewID("secretuse")
	use.CreatedAt = now()
	_, e := s.db.ExecContext(ctx, "INSERT INTO secret_uses(tenant_id,data) VALUES(?,?)", use.TenantID, jsonData(use))
	return e
}

// SecretUses is an internal bounded audit view, not a public value endpoint.
func (s *Store) SecretUses(ctx context.Context, tenant string) ([]core.SecretUse, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM secret_uses WHERE tenant_id=? ORDER BY order_id LIMIT 1000", tenant)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.SecretUse{}
	for rows.Next() {
		var b []byte
		var u core.SecretUse
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &u); e != nil {
			return nil, e
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
