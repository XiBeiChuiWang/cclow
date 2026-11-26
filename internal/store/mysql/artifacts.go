package mysql

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func saveArtifact(ctx context.Context, tx *sql.Tx, l core.Lease, v core.Artifact) error {
	if v.TenantID != l.TenantID || v.RunID != l.RunID || v.ConversationID != l.ConversationID {
		return core.NotFound()
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO artifacts (tenant_id,id,conversation_id,run_id,created_at,data) VALUES (?,?,?,?,?,?)", v.TenantID, v.ID, v.ConversationID, v.RunID, v.CreatedAt, jsonData(v))
	return e
}
func (s *Store) GetArtifact(ctx context.Context, tenant, id string) (core.Artifact, error) {
	var raw []byte
	var v core.Artifact
	e := s.db.QueryRowContext(ctx, "SELECT data FROM artifacts WHERE tenant_id=? AND id=?", tenant, id).Scan(&raw)
	if e != nil {
		return v, noRows(e)
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
func (s *Store) ListArtifacts(ctx context.Context, tenant string, o core.ListOptions) (core.Page[core.Artifact], error) {
	out := core.Page[core.Artifact]{Items: []core.Artifact{}}
	cur, e := listCursor(tenant, "artifacts", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query := "SELECT data FROM artifacts WHERE tenant_id=?"
	args := []any{tenant}
	query, args = constrainList(query, args, o)
	query, args = constrainResourceAccess(query, args, o, "artifacts")
	if o.ConversationID != "" {
		query += " AND conversation_id=?"
		args = append(args, o.ConversationID)
	}
	if o.RunID != "" {
		query += " AND run_id=?"
		args = append(args, o.RunID)
	}
	if o.MediaType != "" {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.media_type'))=?"
		args = append(args, o.MediaType)
	}
	if cur.ID != "" {
		query += " AND (created_at<? OR (created_at=? AND id<?))"
		args = append(args, cur.At, cur.At, cur.ID)
	}
	query += " ORDER BY created_at DESC,id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, e := s.db.QueryContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v core.Artifact
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		out.HasMore = true
		last := out.Items[limit-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, nil
}
