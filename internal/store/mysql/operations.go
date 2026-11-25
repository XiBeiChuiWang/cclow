package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) SubmitCompaction(ctx context.Context, p core.Principal, conv, focus, key string, cfg core.AgentConfig) (core.Operation, bool, error) {
	var op core.Operation
	replay := false
	if cfg.TenantID != p.TenantID || !p.Allows(cfg.AgentID, cfg.BindingID) {
		return op, false, core.NotFound()
	}
	if len(focus) > 4096 {
		return op, false, core.Invalid("INVALID_FOCUS", "focus exceeds 4096 bytes")
	}
	hash, e := fingerprint(struct{ Conversation, Focus string }{conv, focus})
	if e != nil {
		return op, false, e
	}
	operation := "compact:" + conv
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, operation, key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &op)
		}
		c, e := s.lockConversation(ctx, tx, p.TenantID, conv)
		if e != nil {
			return e
		}
		if c.value.AgentID != cfg.AgentID || c.value.BindingID != cfg.BindingID {
			return core.NotFound()
		}
		if e = s.admitRun(ctx, tx, p.TenantID, cfg.BindingID); e != nil {
			return e
		}
		at := now()
		run := core.Run{ID: core.NewID("run"), TenantID: p.TenantID, ConversationID: conv, AgentID: cfg.AgentID, BindingID: cfg.BindingID, Status: "queued", Trigger: "compaction", SourceRequestID: core.NewID("maintenance"), ConfigRevision: cfg.Version, InitiatedBy: p, Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: focus}}}, FinalMessageIDs: []string{}, ArtifactIDs: []string{}, CreatedAt: at}
		if _, e = tx.ExecContext(ctx, "INSERT INTO runs (tenant_id,id,conversation_id,status,created_at,data,config) VALUES (?,?,?,?,?,?,?)", p.TenantID, run.ID, conv, run.Status, at, jsonData(run), jsonData(cfg)); e != nil {
			return e
		}
		op = core.Operation{ID: core.NewID("operation"), TenantID: p.TenantID, ConversationID: conv, AgentID: cfg.AgentID, BindingID: cfg.BindingID, RunID: run.ID, Kind: "compaction", TargetRef: conv, Status: "queued", Focus: focus, InitiatedBy: p, CreatedAt: at}
		if _, e = tx.ExecContext(ctx, "INSERT INTO operations (tenant_id,id,conversation_id,run_id,created_at,data) VALUES (?,?,?,?,?,?)", p.TenantID, op.ID, conv, run.ID, at, jsonData(op)); e != nil {
			return e
		}
		if e = s.appendEvent(ctx, tx, &c, run.ID, "run.queued", map[string]any{"run_id": run.ID, "operation_id": op.ID, "trigger_type": "compaction", "status": "queued"}); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, operation, key, op)
	})
	return op, replay, e
}
func (s *Store) GetOperation(ctx context.Context, tenant, id string) (core.Operation, error) {
	var v core.Operation
	var opRaw, runRaw []byte
	e := s.db.QueryRowContext(ctx, "SELECT data FROM async_operations WHERE tenant_id=? AND id=?", tenant, id).Scan(&opRaw)
	if e == nil {
		e = json.Unmarshal(opRaw, &v)
		return v, e
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return v, e
	}
	e = s.db.QueryRowContext(ctx, "SELECT o.data,r.data FROM operations o JOIN runs r ON r.tenant_id=o.tenant_id AND r.id=o.run_id WHERE o.tenant_id=? AND o.id=?", tenant, id).Scan(&opRaw, &runRaw)
	if e != nil {
		return v, noRows(e)
	}
	if e = json.Unmarshal(opRaw, &v); e != nil {
		return v, e
	}
	var run core.Run
	if e = json.Unmarshal(runRaw, &run); e != nil {
		return v, e
	}
	v.Status = run.Status
	v.StartedAt = run.StartedAt
	v.FinishedAt = run.FinishedAt
	v.Error = run.Error
	if run.Status == "succeeded" {
		var raw []byte
		e = s.db.QueryRowContext(ctx, "SELECT data FROM compactions WHERE tenant_id=? AND run_id=? ORDER BY covered_until_seq DESC LIMIT 1", tenant, run.ID).Scan(&raw)
		if errors.Is(e, sql.ErrNoRows) {
			v.Result = map[string]any{"no_op": true}
		} else if e != nil {
			return v, e
		} else {
			var comp core.Compaction
			if e = json.Unmarshal(raw, &comp); e != nil {
				return v, e
			}
			v.Result = map[string]any{"compaction_id": comp.ID, "covered_until_seq": comp.CoveredUntilSeq}
		}
	}
	return v, nil
}
func (s *Store) ListOperations(ctx context.Context, tenant string, o core.ListOptions) (core.Page[core.Operation], error) {
	out := core.Page[core.Operation]{Items: []core.Operation{}}
	cur, e := listCursor(tenant, "operations", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query := `SELECT data FROM (SELECT o.tenant_id,o.id,o.conversation_id,o.created_at,JSON_SET(o.data,'$.status',r.status) AS data,r.status FROM operations o JOIN runs r ON r.tenant_id=o.tenant_id AND r.id=o.run_id UNION ALL SELECT tenant_id,id,conversation_id,created_at,data,JSON_UNQUOTE(JSON_EXTRACT(data,'$.status')) AS status FROM async_operations) AS all_operations WHERE tenant_id=?`
	args := []any{tenant}
	query, args = constrainList(query, args, o)
	if o.ExcludeConfiguration {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.kind')) NOT IN ('resource_check','skill_refresh')"
	}
	if o.ConversationID != "" {
		query += " AND conversation_id=?"
		args = append(args, o.ConversationID)
	}
	if o.TargetRef != "" {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.target_ref'))=?"
		args = append(args, o.TargetRef)
	}
	if o.Kind != "" {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.kind'))=?"
		args = append(args, o.Kind)
	}
	if o.Status != "" {
		query += " AND status=?"
		args = append(args, o.Status)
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
	ids := []string{}
	for rows.Next() {
		var raw []byte
		var op core.Operation
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return out, e
		}
		if e = json.Unmarshal(raw, &op); e != nil {
			rows.Close()
			return out, e
		}
		ids = append(ids, op.ID)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(ids) > limit {
		ids = ids[:limit]
		out.HasMore = true
	}
	for _, id := range ids {
		v, e := s.GetOperation(ctx, tenant, id)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if out.HasMore {
		last := out.Items[len(out.Items)-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, nil
}
func (s *Store) CompleteMaintenance(ctx context.Context, l core.Lease) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if r.value.Trigger != "compaction" {
			return core.Invalid("INVALID_OPERATION", "run is not a context maintenance operation")
		}
		return s.finishLocked(ctx, tx, &c, &r, l, "succeeded", nil)
	})
}
func (s *Store) GetCompaction(ctx context.Context, tenant, conv, id string) (core.Compaction, error) {
	var raw []byte
	var v core.Compaction
	e := s.db.QueryRowContext(ctx, "SELECT data FROM compactions WHERE tenant_id=? AND conversation_id=? AND id=?", tenant, conv, id).Scan(&raw)
	if e != nil {
		return v, noRows(e)
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
func (s *Store) ListCompactions(ctx context.Context, tenant, conv string, o core.ListOptions) (core.Page[core.Compaction], error) {
	out := core.Page[core.Compaction]{Items: []core.Compaction{}}
	o.ConversationID = conv
	cur, e := listCursor(tenant, "compactions", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	query := "SELECT data FROM compactions WHERE tenant_id=? AND conversation_id=?"
	args := []any{tenant, conv}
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
		var v core.Compaction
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
