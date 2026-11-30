package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"slices"
)

func recordToolAttempt(ctx context.Context, tx *sql.Tx, v core.ToolInvocation, state string) error {
	if state == "" {
		state = v.State
	}
	at := v.CreatedAt
	if v.ExecutionCreatedAt != nil {
		at = *v.ExecutionCreatedAt
	}
	projected := core.ProjectTool(v, "")
	confirmation := projected.Confirmation
	if state == "unknown" {
		confirmation = "uncertain"
	}
	a := core.ToolExecutionAttempt{ID: v.ExecutionID(), InvocationID: v.ID, RunID: v.RunID, State: state, Confirmation: confirmation, StartAuthorized: v.StartAuthorized, AuthorizationResolutionID: v.AuthorizationResolutionID, Result: projected.Result, CreatedAt: at, UpdatedAt: now()}
	_, e := tx.ExecContext(ctx, "INSERT INTO tool_execution_attempts(tenant_id,id,invocation_id,run_id,state,data,private_snapshot) VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE state=VALUES(state),data=VALUES(data),private_snapshot=VALUES(private_snapshot)", v.TenantID, a.ID, v.ID, v.RunID, state, jsonData(a), jsonData(v))
	return e
}
func markUncertainToolAttempts(ctx context.Context, tx *sql.Tx, tenant, run string) error {
	rows, e := tx.QueryContext(ctx, "SELECT data FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed'", tenant, run)
	if e != nil {
		return e
	}
	all := []core.ToolInvocation{}
	for rows.Next() {
		var raw []byte
		var v core.ToolInvocation
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			rows.Close()
			return e
		}
		if v.StartAuthorized {
			all = append(all, v)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, v := range all {
		if e = recordToolAttempt(ctx, tx, v, "unknown"); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) ToolExecutionAttempts(ctx context.Context, tenant, invocation string) ([]core.ToolExecutionAttempt, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM tool_execution_attempts WHERE tenant_id=? AND invocation_id=? ORDER BY order_id DESC LIMIT 100", tenant, invocation)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.ToolExecutionAttempt{}
	for rows.Next() {
		var raw []byte
		var a core.ToolExecutionAttempt
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &a); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	slices.Reverse(out)
	return out, rows.Err()
}
