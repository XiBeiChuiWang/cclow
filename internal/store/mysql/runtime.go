package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) Claim(ctx context.Context, owner string, duration time.Duration) (*core.ClaimedRun, error) {
	var result *core.ClaimedRun
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		var tenant, id string
		var active sql.NullString
		var epoch int64
		if e := lockAdmission(ctx, tx); e != nil {
			return e
		}
		var activeCount int
		if e := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversations WHERE active_run_id IS NOT NULL AND lease_until>UTC_TIMESTAMP(6)").Scan(&activeCount); e != nil {
			return e
		}
		if activeCount >= s.RuntimeLimits().MaxActiveRuns {
			return nil
		}
		err := tx.QueryRowContext(ctx, `SELECT c.tenant_id,c.id,c.active_run_id,c.execution_epoch FROM conversations c WHERE c.blocked=FALSE AND ((c.active_run_id IS NOT NULL AND c.lease_until<=UTC_TIMESTAMP(6)) OR (c.active_run_id IS NULL AND EXISTS (SELECT 1 FROM runs r WHERE r.tenant_id=c.tenant_id AND r.conversation_id=c.id AND r.status IN ('queued','canceling')))) AND (SELECT COUNT(*) FROM conversations owned WHERE owned.tenant_id=c.tenant_id AND owned.active_run_id IS NOT NULL AND owned.lease_until>UTC_TIMESTAMP(6)) < LEAST(?,COALESCE(NULLIF(CAST(JSON_UNQUOTE(JSON_EXTRACT((SELECT config.data FROM control_resources config WHERE config.tenant_id=c.tenant_id AND config.kind='tenant' AND config.id=c.tenant_id),'$.configuration.limits.max_active_runs')) AS UNSIGNED),0),?)) ORDER BY c.updated_at,c.id LIMIT 1 FOR UPDATE SKIP LOCKED`, s.RuntimeLimits().MaxActiveRuns, s.RuntimeLimits().MaxActiveRuns).Scan(&tenant, &id, &active, &epoch)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var r runRecord
		if active.Valid {
			r, err = readRun(ctx, tx, tenant, active.String)
		} else {
			r, err = scanRun(tx.QueryRowContext(ctx, "SELECT data,config,admitted FROM runs WHERE tenant_id=? AND conversation_id=? AND status IN ('queued','canceling') ORDER BY order_id LIMIT 1", tenant, id))
		}
		if err != nil {
			return err
		}
		if r.value.Terminal() {
			return fmt.Errorf("terminal run unexpectedly owns a conversation")
		}
		epoch++
		until := now().Add(duration)
		_, err = tx.ExecContext(ctx, "UPDATE conversations SET active_run_id=?,lease_owner=?,lease_until=?,execution_epoch=? WHERE tenant_id=? AND id=?", r.value.ID, owner, until, epoch, tenant, id)
		if err != nil {
			return err
		}
		at := now()
		if r.value.StartedAt == nil {
			r.value.StartedAt = &at
		}
		if r.value.CancelRequested {
			r.value.Status = "canceling"
		} else {
			r.value.Status = "running"
		}
		if err = s.saveRun(ctx, tx, r); err != nil {
			return err
		}
		c, err := s.lockConversation(ctx, tx, tenant, id)
		if err != nil {
			return err
		}
		if err = s.appendEvent(ctx, tx, &c, r.value.ID, "run.started", map[string]any{"run_id": r.value.ID, "recovered": active.Valid}); err != nil {
			return err
		}
		result = &core.ClaimedRun{Run: r.value, Config: r.config, Lease: core.Lease{TenantID: tenant, ConversationID: id, RunID: r.value.ID, Owner: owner, Epoch: epoch}}
		return nil
	})
	return result, err
}
func (s *Store) Renew(ctx context.Context, l core.Lease, duration time.Duration) (bool, error) {
	canceled := false
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		_, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		canceled = r.value.CancelRequested
		_, e = tx.ExecContext(ctx, "UPDATE conversations SET lease_until=? WHERE tenant_id=? AND id=? AND execution_epoch=?", now().Add(duration), l.TenantID, l.ConversationID, l.Epoch)
		return e
	})
	return canceled, err
}
func (s *Store) Admit(ctx context.Context, l core.Lease) ([]core.Message, error) {
	var messages []core.Message
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if r.value.CancelRequested {
			return core.Conflict("RUN_CANCELING", "run is being canceled")
		}
		if !r.admitted && r.value.Trigger != "compaction" {
			if _, e := readConversationInputs(ctx, tx, l.TenantID, l.ConversationID, l.RunID); e != nil {
				return e
			}
			m := core.Message{ID: core.NewID("msg"), ConversationID: l.ConversationID, RunID: l.RunID, Role: "user", Content: r.value.Input.Content, CreatedAt: now()}
			if e = s.appendMessage(ctx, tx, &c, &m); e != nil {
				return e
			}
			r.admitted = true
			if e = s.saveRun(ctx, tx, r); e != nil {
				return e
			}
			if e = s.appendEvent(ctx, tx, &c, l.RunID, "input.admitted", map[string]any{"source_request_id": r.value.SourceRequestID, "message_id": m.ID}); e != nil {
				return e
			}
		}
		state, e := readContextState(ctx, tx, l)
		if e == nil && state.Truncated {
			return core.Conflict("HISTORY_LIMIT_EXCEEDED", "effective history exceeds supported limit; compact before continuing")
		}
		messages = state.Messages
		return e
	})
	return messages, err
}
func (s *Store) appendMessage(ctx context.Context, tx *sql.Tx, c *convRecord, m *core.Message) error {
	m.Seq = strconv.FormatInt(c.seq+1, 10)
	if e := s.appendEvent(ctx, tx, c, m.RunID, "message.committed", m); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO messages (tenant_id,conversation_id,id,run_id,seq,data,reasoning_content) VALUES (?,?,?,?,?,?,?)", c.value.TenantID, c.value.ID, m.ID, m.RunID, c.seq, jsonData(persistedMessage{Message: *m, PrivateModelState: m.ModelState}), m.ReasoningContent)
	return e
}
func (s *Store) StartAttempt(ctx context.Context, l core.Lease, request core.ModelRequest) (core.Attempt, error) {
	var result core.Attempt
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		_, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if r.value.CancelRequested {
			return core.Conflict("RUN_CANCELING", "run is being canceled")
		}
		if request.Purpose != "compaction" && r.value.StepAttemptCount >= r.config.MaxAttempts {
			return core.Conflict("ATTEMPT_BUDGET_EXCEEDED", "model attempt budget exhausted")
		}
		_, e = tx.ExecContext(ctx, "UPDATE model_attempts SET status='interrupted',finished_at=?,error_json=? WHERE tenant_id=? AND run_id=? AND status='running'", now(), jsonData(core.Conflict("PROCESS_INTERRUPTED", "previous model attempt was interrupted")), l.TenantID, l.RunID)
		if e != nil {
			return e
		}
		var pending int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed'", l.TenantID, l.RunID).Scan(&pending); e != nil {
			return e
		}
		if pending > 0 {
			return core.Conflict("PENDING_TOOLS", "tool batch must finish before another model request")
		}
		if request.Purpose != "compaction" && r.value.ModelStepCount >= r.config.MaxSteps {
			return core.Conflict("STEP_BUDGET_EXCEEDED", "model step budget exhausted")
		}
		r.value.AttemptCount++
		if request.Purpose == "compaction" {
			policy, err := r.config.Context.Normalize(r.config.Model)
			if err != nil {
				return err
			}
			if r.value.CompactionCount >= policy.MaxCompactions || r.value.SummaryAttemptCount >= policy.MaxSummaryAttempts {
				return core.Conflict("COMPACTION_BUDGET_EXCEEDED", "summary attempt or compaction budget exhausted")
			}
			r.value.SummaryAttemptCount++
		} else {
			r.value.StepAttemptCount++
		}
		result = core.Attempt{ID: core.NewID("attempt"), MessageID: core.NewID("msg"), Number: r.value.AttemptCount}
		_, e = tx.ExecContext(ctx, "INSERT INTO model_attempts (tenant_id,id,run_id,message_id,attempt_number,status,started_at,request_json) VALUES (?,?,?,?,?,'running',?,?)", l.TenantID, result.ID, l.RunID, result.MessageID, result.Number, now(), jsonData(request))
		if e != nil {
			return e
		}
		return s.saveRun(ctx, tx, r)
	})
	return result, err
}
func (s *Store) FailAttempt(ctx context.Context, l core.Lease, id string, problem *core.Error) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		if _, _, e := s.checkLease(ctx, tx, l); e != nil {
			return e
		}
		res, e := tx.ExecContext(ctx, "UPDATE model_attempts SET status='failed',finished_at=?,error_json=? WHERE tenant_id=? AND run_id=? AND id=? AND status='running'", now(), jsonData(problem), l.TenantID, l.RunID, id)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return core.Conflict("ATTEMPT_CONFLICT", "attempt is not running")
		}
		return nil
	})
}
func (s *Store) CommitResponse(ctx context.Context, l core.Lease, a core.Attempt, response core.ModelResponse) error {
	if len(response.ToolCalls) > 0 {
		return core.Invalid("TOOLS_UNAVAILABLE", "tool calls are not executable in this release")
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if r.value.CancelRequested {
			return s.finishLocked(ctx, tx, &c, &r, l, "canceled", nil)
		}
		res, e := tx.ExecContext(ctx, "UPDATE model_attempts SET status='succeeded',finished_at=?,response_json=? WHERE tenant_id=? AND run_id=? AND id=? AND message_id=? AND status='running'", now(), jsonData(response), l.TenantID, l.RunID, a.ID, a.MessageID)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return core.Conflict("ATTEMPT_CONFLICT", "attempt is not running")
		}
		m := core.Message{ID: a.MessageID, ConversationID: l.ConversationID, RunID: l.RunID, Role: "assistant", Content: []core.ContentBlock{{Type: "text", Text: response.Text}}, ReasoningContent: response.Reasoning, ModelState: response.ModelState, CreatedAt: now()}
		if e = s.appendMessage(ctx, tx, &c, &m); e != nil {
			return e
		}
		r.value.ModelStepCount++
		r.value.FinalMessageIDs = []string{m.ID}
		r.value.Usage.InputTokens += response.Usage.InputTokens
		r.value.Usage.OutputTokens += response.Usage.OutputTokens
		r.value.Usage.TotalTokens += response.Usage.TotalTokens
		return s.finishLocked(ctx, tx, &c, &r, l, "succeeded", nil)
	})
}
func (s *Store) Finish(ctx context.Context, l core.Lease, status string, problem *core.Error) error {
	if status != "failed" && status != "canceled" && status != "needs_attention" {
		return core.Invalid("INVALID_TERMINAL_STATE", "invalid runtime completion state")
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		return s.finishLocked(ctx, tx, &c, &r, l, status, problem)
	})
}
func (s *Store) finishLocked(ctx context.Context, tx *sql.Tx, c *convRecord, r *runRecord, l core.Lease, status string, problem *core.Error) error {
	if r.value.CancelRequested && status != "needs_attention" {
		status = "canceled"
		problem = nil
	}
	at := now()
	r.value.Status = status
	r.value.FinishedAt = &at
	if status == "needs_attention" {
		r.value.FinishedAt = nil
		r.value.AttentionSince = &at
		if e := markUncertainToolAttempts(ctx, tx, l.TenantID, l.RunID); e != nil {
			return e
		}
	}
	r.value.Error = problem
	if status == "needs_attention" {
		c.value.Blocked = true
	}
	if e := s.saveRun(ctx, tx, *r); e != nil {
		return e
	}
	kind := "run." + status
	if status == "succeeded" {
		kind = "run.completed"
	}
	if e := s.appendEvent(ctx, tx, c, l.RunID, kind, map[string]any{"run_id": l.RunID, "status": status, "final_message_ids": r.value.FinalMessageIDs, "error": problem}); e != nil {
		return e
	}
	if e := s.enqueueDelivery(ctx, tx, c, *r, kind); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, "UPDATE conversations SET active_run_id=NULL,lease_owner=NULL,lease_until=NULL WHERE tenant_id=? AND id=? AND execution_epoch=?", l.TenantID, l.ConversationID, l.Epoch)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "UPDATE model_attempts SET status='interrupted',finished_at=? WHERE tenant_id=? AND run_id=? AND status='running'", at, l.TenantID, l.RunID)
	return e
}

// Kept explicit so malformed database state is not mistaken for an empty history.
type persistedMessage struct {
	core.Message
	PrivateModelState json.RawMessage `json:"_model_state,omitempty"`
}

func decodeMessage(raw []byte, reason string) (core.Message, error) {
	var saved persistedMessage
	e := json.Unmarshal(raw, &saved)
	saved.Message.ReasoningContent = reason
	saved.Message.ModelState = saved.PrivateModelState
	return saved.Message, e
}
