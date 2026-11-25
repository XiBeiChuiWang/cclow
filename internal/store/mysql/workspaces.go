package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func ensureWorkspace(ctx context.Context, tx *sql.Tx, cfg core.AgentConfig, conversation string) error {
	hasWorkspace := cfg.Execution != nil || len(cfg.ProcessTools) > 0
	for _, server := range cfg.MCPServers {
		if server.Transport == "stdio" {
			hasWorkspace = true
		}
	}
	if !hasWorkspace {
		return nil
	}
	at := now()
	w := core.Workspace{ID: core.WorkspaceID(cfg.TenantID, conversation), TenantID: cfg.TenantID, ConversationID: conversation, AgentID: cfg.AgentID, BindingID: cfg.BindingID, ConfigRevision: cfg.Version, CreatedAt: at, UpdatedAt: at}
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT data FROM workspaces WHERE tenant_id=? AND id=? FOR UPDATE", w.TenantID, w.ID).Scan(&raw)
	if e == nil {
		var old core.Workspace
		if e = json.Unmarshal(raw, &old); e != nil {
			return e
		}
		w.CreatedAt = old.CreatedAt
	} else if e != sql.ErrNoRows {
		return e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO workspaces(tenant_id,id,conversation_id,agent_id,binding_id,data) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE data=VALUES(data)", w.TenantID, w.ID, w.ConversationID, w.AgentID, w.BindingID, jsonData(w))
	return e
}
func (s *Store) GetWorkspace(ctx context.Context, p core.Principal, id string) (core.Workspace, error) {
	var w core.Workspace
	var raw []byte
	e := s.db.QueryRowContext(ctx, "SELECT data FROM workspaces WHERE tenant_id=? AND id=?", p.TenantID, id).Scan(&raw)
	if e != nil {
		return w, noRows(e)
	}
	if e = json.Unmarshal(raw, &w); e != nil {
		return w, e
	}
	if !p.Allows(w.AgentID, w.BindingID) {
		return core.Workspace{}, core.NotFound()
	}
	return w, nil
}
func (s *Store) ListWorkspaces(ctx context.Context, p core.Principal, o core.ListOptions) (core.Page[core.Workspace], error) {
	out := core.Page[core.Workspace]{Items: []core.Workspace{}}
	cur, e := listCursor(p.TenantID, "workspaces", o)
	if e != nil {
		return out, e
	}
	query := "SELECT data FROM workspaces WHERE tenant_id=?"
	args := []any{p.TenantID}
	query, args = constrainList(query, args, o)
	if o.ConversationID != "" {
		query += " AND conversation_id=?"
		args = append(args, o.ConversationID)
	}
	if cur.ID != "" {
		query += " AND id>?"
		args = append(args, cur.ID)
	}
	n := o.Limit
	if n < 1 || n > 100 {
		n = 20
	}
	query += " ORDER BY id LIMIT ?"
	args = append(args, n+1)
	rows, e := s.db.QueryContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var w core.Workspace
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &w); e != nil {
			return out, e
		}
		out.Items = append(out.Items, w)
	}
	if len(out.Items) > n {
		out.Items = out.Items[:n]
		out.HasMore = true
		last := out.Items[n-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, rows.Err()
}
