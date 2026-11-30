package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) CommitToolBatch(ctx context.Context, l core.Lease, a core.Attempt, response core.ModelResponse, definitions []core.ToolDefinition) error {
	if len(response.ToolCalls) == 0 || len(response.ToolCalls) > 64 {
		return core.Invalid("INVALID_TOOL_BATCH", "expected 1-64 complete tool calls")
	}
	names := map[string]bool{}
	declarations := map[string]core.ToolDefinition{}
	for _, d := range definitions {
		names[d.Name] = true
		declarations[d.Name] = d
	}
	ids := map[string]bool{}
	for _, call := range response.ToolCalls {
		var args map[string]json.RawMessage
		if !names[call.Name] || call.ID == "" || ids[call.ID] || json.Unmarshal([]byte(call.Arguments), &args) != nil || args == nil {
			return core.Invalid("INVALID_TOOL_CALL", "invalid tool name, call ID or JSON arguments")
		}
		ids[call.ID] = true
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if e = ensureWorkspace(ctx, tx, r.config, l.ConversationID); e != nil {
			return e
		}
		if r.value.CancelRequested {
			return core.Conflict("RUN_CANCELING", "run is being canceled")
		}
		var raw []byte
		var messageID string
		e = tx.QueryRowContext(ctx, "SELECT request_json,message_id FROM model_attempts WHERE tenant_id=? AND run_id=? AND id=? AND status='running'", l.TenantID, l.RunID, a.ID).Scan(&raw, &messageID)
		if e != nil {
			return core.Conflict("ATTEMPT_CONFLICT", "attempt is not running")
		}
		if messageID != a.MessageID {
			return core.Conflict("ATTEMPT_CONFLICT", "message does not belong to attempt")
		}
		var request core.ModelRequest
		if e = json.Unmarshal(raw, &request); e != nil {
			return e
		}
		if !equalJSON(request.Tools, definitions) {
			return core.Conflict("TOOL_DEFINITION_CONFLICT", "tool declarations changed since request preparation")
		}
		m := core.Message{ID: a.MessageID, ConversationID: l.ConversationID, RunID: l.RunID, Role: "assistant", Content: []core.ContentBlock{{Type: "text", Text: response.Text}}, ToolCalls: response.ToolCalls, ReasoningContent: response.Reasoning, ModelState: response.ModelState, CreatedAt: now()}
		if e = s.appendMessage(ctx, tx, &c, &m); e != nil {
			return e
		}
		for position, call := range response.ToolCalls {
			v := core.ToolInvocation{Definition: declarations[call.Name], ID: core.NewID("inv"), TenantID: l.TenantID, ConversationID: l.ConversationID, RunID: l.RunID, AttemptID: a.ID, ToolCall: call, Position: position, State: "pending", CreatedAt: now()}
			if r.value.Trigger == "debug" {
				v.DebugTrace = core.NewToolTrace(v, r.config)
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO tool_invocations (tenant_id,id,conversation_id,run_id,attempt_id,position,state,data) VALUES (?,?,?,?,?,?,?,?)", v.TenantID, v.ID, v.ConversationID, v.RunID, v.AttemptID, v.Position, v.State, jsonData(v)); e != nil {
				return e
			}
			if e = recordToolAttempt(ctx, tx, v, ""); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, "UPDATE model_attempts SET status='succeeded',finished_at=?,response_json=? WHERE tenant_id=? AND id=?", now(), jsonData(response), l.TenantID, a.ID); e != nil {
			return e
		}
		r.value.ModelStepCount++
		r.value.StepAttemptCount = 0
		r.value.Status = "waiting_tool"
		addUsage(&r.value, response.Usage)
		if e = s.saveRun(ctx, tx, r); e != nil {
			return e
		}
		return s.appendEvent(ctx, tx, &c, l.RunID, "run.status_changed", map[string]any{"run_id": l.RunID, "status": "waiting_tool"})
	})
}
func addUsage(r *core.Run, u core.Usage) {
	r.Usage.InputTokens += u.InputTokens
	r.Usage.OutputTokens += u.OutputTokens
	r.Usage.TotalTokens += u.TotalTokens
}
func readTool(ctx context.Context, tx *sql.Tx, l core.Lease, id string) (core.ToolInvocation, error) {
	var raw []byte
	var v core.ToolInvocation
	e := tx.QueryRowContext(ctx, "SELECT data FROM tool_invocations WHERE tenant_id=? AND run_id=? AND id=?", l.TenantID, l.RunID, id).Scan(&raw)
	if e != nil {
		return v, noRows(e)
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
func saveTool(ctx context.Context, tx *sql.Tx, v core.ToolInvocation) error {
	_, e := tx.ExecContext(ctx, "UPDATE tool_invocations SET state=?,data=? WHERE tenant_id=? AND id=?", v.State, jsonData(v), v.TenantID, v.ID)
	if e != nil {
		return e
	}
	return recordToolAttempt(ctx, tx, v, "")
}
func (s *Store) PendingTools(ctx context.Context, l core.Lease) ([]core.ToolInvocation, error) {
	out := []core.ToolInvocation{}
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		if _, _, e := s.checkLease(ctx, tx, l); e != nil {
			return e
		}
		rows, e := tx.QueryContext(ctx, "SELECT data FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed' ORDER BY position", l.TenantID, l.RunID)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			var v core.ToolInvocation
			if e = rows.Scan(&raw); e != nil {
				return e
			}
			if e = json.Unmarshal(raw, &v); e != nil {
				return e
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, e
}
func (s *Store) AuthorizeToolStart(ctx context.Context, l core.Lease, id string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if r.value.CancelRequested {
			return core.Conflict("RUN_CANCELING", "run is being canceled")
		}
		v, e := readTool(ctx, tx, l, id)
		if e != nil {
			return e
		}
		if v.State == "completed" || v.StartAuthorized {
			return core.Conflict("START_ALREADY_AUTHORIZED", "tool start was already authorized; inspect existing execution")
		}
		var preceding int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed' AND position<?", l.TenantID, l.RunID, v.Position).Scan(&preceding); e != nil {
			return e
		}
		if preceding > 0 {
			return core.Conflict("TOOL_ORDER_CONFLICT", "earlier tool calls must finish first")
		}
		v.StartAuthorized = true
		v.State = "running"
		if e = saveTool(ctx, tx, v); e != nil {
			return e
		}
		return s.appendEvent(ctx, tx, &c, l.RunID, "tool.invocation_started", map[string]any{"invocation_id": v.ID, "execution_attempt_id": v.ExecutionID(), "tool_name": v.ToolCall.Name})
	})
}
func (s *Store) CommitToolResult(ctx context.Context, l core.Lease, id string, result core.ToolResult) error {
	if len(jsonData(result)) > 256<<10 {
		return core.Invalid("TOOL_OUTPUT_TOO_LARGE", "tool result exceeds 256 KiB")
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		return s.completeToolLocked(ctx, tx, &c, &r, l, id, result, "confirmed")
	})
}

func equalJSON(a, b any) bool {
	var x, y any
	if json.Unmarshal(jsonData(a), &x) != nil || json.Unmarshal(jsonData(b), &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

func (s *Store) completeToolLocked(ctx context.Context, tx *sql.Tx, c *convRecord, r *runRecord, l core.Lease, id string, result core.ToolResult, confirmation string) error {
	v, e := readTool(ctx, tx, l, id)
	if e != nil {
		return e
	}
	if v.State == "completed" {
		if !equalJSON(v.Result, result) {
			return core.Conflict("TOOL_RESULT_CONFLICT", "result is immutable")
		}
		return nil
	}
	var preceding int
	if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed' AND position<?", l.TenantID, l.RunID, v.Position).Scan(&preceding); e != nil {
		return e
	}
	if preceding > 0 {
		return core.Conflict("TOOL_ORDER_CONFLICT", "earlier tool calls must finish first")
	}
	for _, artifact := range result.Artifacts {
		if e = saveArtifact(ctx, tx, l, artifact); e != nil {
			return e
		}
	}
	v.State = "completed"
	v.Confirmation = confirmation
	v.Result = &result
	if v.DebugTrace != nil {
		v.DebugTrace.WorkspaceChanges = result.WorkspaceChanges
	}
	if e = saveTool(ctx, tx, v); e != nil {
		return e
	}
	m := core.Message{ID: core.NewID("msg"), ConversationID: l.ConversationID, RunID: l.RunID, Role: "tool", ToolCallID: v.ToolCall.ID, Content: []core.ContentBlock{{Type: "text", Text: string(jsonData(result))}}, CreatedAt: now()}
	if e = s.appendMessage(ctx, tx, c, &m); e != nil {
		return e
	}
	for _, artifact := range result.ArtifactIDs {
		r.value.ArtifactIDs = append(r.value.ArtifactIDs, artifact)
	}
	var pending int
	if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed'", l.TenantID, l.RunID).Scan(&pending); e != nil {
		return e
	}
	if pending == 0 && !r.value.CancelRequested {
		r.value.Status = "running"
	}
	if e = s.saveRun(ctx, tx, *r); e != nil {
		return e
	}
	return s.appendEvent(ctx, tx, c, l.RunID, "tool.invocation_finished", map[string]any{"invocation_id": v.ID, "execution_attempt_id": v.ExecutionID(), "tool_name": v.ToolCall.Name, "result": result})
}
