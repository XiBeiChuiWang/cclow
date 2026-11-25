package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"net/url"
	"strings"
	"time"
)

func validateResolutionCommand(cmd core.ResolutionCommand) error {
	if cmd.InvocationID == "" || len(cmd.InvocationID) > 96 || strings.TrimSpace(cmd.Reason) == "" || len(cmd.Reason) > 4096 {
		return core.Invalid("INVALID_RESOLUTION", "invocation_id and a reason up to 4096 bytes are required")
	}
	switch cmd.Action {
	case "confirm_result":
		if cmd.Result == nil || len(jsonData(cmd.Result)) > 256<<10 || len(cmd.Result.Stdout) > 16384 || len(cmd.Result.Stderr) > 16384 || len(cmd.Result.Artifacts) > 0 || len(cmd.Result.ArtifactIDs) > 64 {
			return core.Invalid("INVALID_CONFIRMED_RESULT", "bounded result is required; private artifact metadata is not accepted")
		}
		for _, source := range cmd.Result.Sources {
			u, e := url.Parse(source.URL)
			if e != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
				return core.Invalid("INVALID_CONFIRMED_RESULT", "source URL must be HTTP(S)")
			}
		}
	case "terminate", "authorize_retry":
		if cmd.Result != nil {
			return core.Invalid("INVALID_RESOLUTION", "result is only valid for confirm_result")
		}
	default:
		return core.Invalid("INVALID_RESOLUTION_ACTION", "confirm_result, terminate or authorize_retry is required")
	}
	return nil
}
func (s *Store) ResolveRun(ctx context.Context, p core.Principal, id, expected, key string, cmd core.ResolutionCommand) (core.Operation, bool, error) {
	var op core.Operation
	replay := false
	if e := validateResolutionCommand(cmd); e != nil {
		return op, false, e
	}
	if expected == "" {
		return op, false, core.Precondition(true)
	}
	hash, e := fingerprint(struct {
		Expected string
		Command  core.ResolutionCommand
	}{expected, cmd})
	if e != nil {
		return op, false, e
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "resolve-run:"+id, key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			if e = json.Unmarshal(cached, &op); e != nil {
				return e
			}
			if !p.Allows(op.AgentID, op.BindingID) {
				return core.NotFound()
			}
			return nil
		}
		r, e := readRun(ctx, tx, p.TenantID, id)
		if e != nil {
			return e
		}
		if !p.Allows(r.value.AgentID, r.value.BindingID) {
			return core.NotFound()
		}
		c, e := s.lockConversation(ctx, tx, p.TenantID, r.value.ConversationID)
		if e != nil {
			return e
		}
		r, e = readRun(ctx, tx, p.TenantID, id)
		if e != nil {
			return e
		}
		if r.value.Status != "needs_attention" || !c.value.Blocked {
			return core.Conflict("RUN_NOT_NEEDS_ATTENTION", "Run is not awaiting explicit execution reconciliation")
		}
		if core.RunETag(r.value) != expected {
			return core.Precondition(false)
		}
		var active sql.NullString
		var epoch int64
		if e = tx.QueryRowContext(ctx, "SELECT active_run_id,execution_epoch FROM conversations WHERE tenant_id=? AND id=?", p.TenantID, c.value.ID).Scan(&active, &epoch); e != nil {
			return e
		}
		if active.Valid {
			return core.Conflict("RUN_STILL_OWNED", "execution still has an active owner")
		}
		lease := core.Lease{TenantID: p.TenantID, ConversationID: c.value.ID, RunID: id, Epoch: epoch}
		invocation, e := readTool(ctx, tx, lease, cmd.InvocationID)
		if e != nil {
			return e
		}
		if invocation.State == "completed" || !invocation.StartAuthorized {
			return core.Conflict("INVOCATION_NOT_UNCERTAIN", "selected invocation has no unresolved execution")
		}
		var before int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed' AND position<?", p.TenantID, id, invocation.Position).Scan(&before); e != nil {
			return e
		}
		if before > 0 {
			return core.Conflict("TOOL_ORDER_CONFLICT", "resolve the earliest uncertain invocation first")
		}
		if r.value.CancelRequested && cmd.Action == "authorize_retry" {
			return core.Conflict("RUN_CANCELING", "retry is not allowed after cancellation intent")
		}
		at := now()
		if cmd.Action == "authorize_retry" && r.value.StartedAt != nil {
			seconds := r.config.MaxRunSeconds
			if seconds <= 0 {
				seconds = 600
			}
			paused := time.Duration(r.value.PausedMilliseconds) * time.Millisecond
			if r.value.AttentionSince != nil && at.After(*r.value.AttentionSince) {
				paused += at.Sub(*r.value.AttentionSince)
			}
			deadline := r.value.StartedAt.Add(time.Duration(seconds)*time.Second + paused)
			if !deadline.After(at) {
				return core.Conflict("RUN_BUDGET_EXHAUSTED", "active Run time budget is exhausted; confirm or terminate before creating new work")
			}
		}
		resolution := core.Resolution{ID: core.NewID("resolution"), TenantID: p.TenantID, RunID: id, InvocationID: invocation.ID, ExecutionAttemptID: invocation.ExecutionID(), Action: cmd.Action, Reason: cmd.Reason, InitiatedBy: p, CreatedAt: at}
		private := jsonData(map[string]any{"invocation": invocation, "provided_result": cmd.Result})
		switch cmd.Action {
		case "confirm_result":
			for _, ref := range cmd.Result.ArtifactIDs {
				var raw []byte
				e := tx.QueryRowContext(ctx, "SELECT data FROM artifacts WHERE tenant_id=? AND id=?", p.TenantID, ref).Scan(&raw)
				if e != nil {
					return core.Invalid("INVALID_CONFIRMED_ARTIFACT", "result artifact must exist in this Run")
				}
				var artifact core.Artifact
				if json.Unmarshal(raw, &artifact) != nil || artifact.RunID != id || artifact.ConversationID != c.value.ID {
					return core.Invalid("INVALID_CONFIRMED_ARTIFACT", "result artifact must exist in this Run")
				}
			}
			if e = s.completeToolLocked(ctx, tx, &c, &r, lease, invocation.ID, *cmd.Result, "confirmed"); e != nil {
				return e
			}
			resolution.Result = core.ProjectTool(core.ToolInvocation{Result: cmd.Result}, "").Result
		case "authorize_retry":
			if e = recordToolAttempt(ctx, tx, invocation, "unknown"); e != nil {
				return e
			}
			invocation.ExecutionAttemptID = core.NewID("execution")
			invocation.ExecutionCreatedAt = &at
			invocation.AuthorizationResolutionID = resolution.ID
			invocation.State = "pending"
			invocation.StartAuthorized = false
			invocation.Result = nil
			invocation.Confirmation = ""
			resolution.NewExecutionAttemptID = invocation.ExecutionAttemptID
			if e = saveTool(ctx, tx, invocation); e != nil {
				return e
			}
		case "terminate":
			rows, e := tx.QueryContext(ctx, "SELECT data FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed' ORDER BY position", p.TenantID, id)
			if e != nil {
				return e
			}
			pending := []core.ToolInvocation{}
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
				pending = append(pending, v)
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
			for _, v := range pending {
				result := core.ToolResult{Canceled: true, ExitCode: 130}
				confirmation := "not_started"
				if v.StartAuthorized {
					confirmation = "abandoned"
					result.Error = core.Conflict("EXECUTION_ABANDONED", "operator terminated this task; external operation outcome remains unknown")
				}
				if e = s.completeToolLocked(ctx, tx, &c, &r, lease, v.ID, result, confirmation); e != nil {
					return e
				}
			}
		}
		if r.value.AttentionSince != nil {
			elapsed := at.Sub(*r.value.AttentionSince).Milliseconds()
			if elapsed > 0 {
				r.value.PausedMilliseconds += elapsed
			}
		}
		r.value.AttentionSince = nil
		c.value.Blocked = false
		r.value.Error = nil
		if cmd.Action == "terminate" {
			r.value.CancelRequested = true
			if e = s.saveConversation(ctx, tx, &c); e != nil {
				return e
			}
			if e = s.finishLocked(ctx, tx, &c, &r, lease, "canceled", nil); e != nil {
				return e
			}
		} else {
			r.value.Status = "queued"
			r.value.FinishedAt = nil
			if e = s.saveRun(ctx, tx, r); e != nil {
				return e
			}
			if e = s.saveConversation(ctx, tx, &c); e != nil {
				return e
			}
			if e = s.appendEvent(ctx, tx, &c, id, "run.queued", map[string]any{"run_id": id, "status": "queued", "resolution_id": resolution.ID}); e != nil {
				return e
			}
		}
		resolution.RunStatus = r.value.Status
		op = core.Operation{ID: core.NewID("operation"), TenantID: p.TenantID, ConversationID: c.value.ID, AgentID: r.value.AgentID, BindingID: r.value.BindingID, RunID: id, Kind: "resolution", TargetRef: id, Status: "succeeded", InitiatedBy: p, CreatedAt: at, StartedAt: &at, FinishedAt: &at, Result: map[string]any{"resolution_id": resolution.ID, "run_id": id, "action": cmd.Action, "run_status": r.value.Status}}
		resolution.OperationID = op.ID
		if _, e = tx.ExecContext(ctx, "INSERT INTO run_resolutions(tenant_id,id,run_id,data,private_snapshot) VALUES(?,?,?,?,?)", p.TenantID, resolution.ID, id, jsonData(resolution), private); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO async_operations(tenant_id,id,conversation_id,created_at,data) VALUES(?,?,?,?,?)", p.TenantID, op.ID, c.value.ID, at, jsonData(op)); e != nil {
			return e
		}
		if e = s.appendEvent(ctx, tx, &c, id, "run.resolved", map[string]any{"resolution_id": resolution.ID, "invocation_id": invocation.ID, "action": cmd.Action, "run_status": r.value.Status}); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "resolve-run:"+id, key, op)
	})
	return op, replay, e
}
func (s *Store) ListResolutions(ctx context.Context, p core.Principal, run string, o core.ListOptions) (core.Page[core.Resolution], error) {
	out := core.Page[core.Resolution]{Items: []core.Resolution{}}
	r, e := s.GetRun(ctx, p.TenantID, run)
	if e != nil {
		return out, e
	}
	if !p.Allows(r.AgentID, r.BindingID) {
		return out, core.NotFound()
	}
	c, e := diagnosticOffset(p.TenantID, run, "resolutions", o.Cursor)
	if e != nil {
		return out, e
	}
	n := o.Limit
	if n < 1 || n > 100 {
		n = 20
	}
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM run_resolutions WHERE tenant_id=? AND run_id=? ORDER BY order_id LIMIT ? OFFSET ?", p.TenantID, run, n+1, c.Offset)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v core.Resolution
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if len(out.Items) > n {
		out.Items = out.Items[:n]
		out.HasMore = true
		out.NextCursor = diagnosticNext(c, n)
	}
	return out, rows.Err()
}
