package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func latestCompaction(ctx context.Context, tx *sql.Tx, tenant, conv string) (*core.Compaction, error) {
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT data FROM compactions WHERE tenant_id=? AND conversation_id=? ORDER BY covered_until_seq DESC LIMIT 1", tenant, conv).Scan(&raw)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var v core.Compaction
	if e = json.Unmarshal(raw, &v); e != nil {
		return nil, e
	}
	return &v, nil
}
func readContextState(ctx context.Context, tx *sql.Tx, l core.Lease) (core.ContextState, error) {
	var state core.ContextState
	var e error
	state.Compaction, e = latestCompaction(ctx, tx, l.TenantID, l.ConversationID)
	if e != nil {
		return state, e
	}
	after := int64(0)
	if state.Compaction != nil {
		after, _ = strconv.ParseInt(state.Compaction.CoveredUntilSeq, 10, 64)
	}
	var last int64
	if e = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq),0) FROM messages WHERE tenant_id=? AND conversation_id=?", l.TenantID, l.ConversationID).Scan(&last); e != nil {
		return state, e
	}
	state.LastMessageSeq = fmt.Sprint(last)
	state.Messages, e = readMessages(ctx, tx, l.TenantID, l.ConversationID, after, 10001, false)
	if e == nil && len(state.Messages) > 10000 {
		state.Messages = state.Messages[:10000]
		// Do not expose a prefix ending halfway through a tool group.
		for i := 0; i < len(state.Messages); i++ {
			if n := len(state.Messages[i].ToolCalls); n > 0 {
				if i+n >= len(state.Messages) {
					state.Messages = state.Messages[:i]
					break
				}
				i += n
			}
		}
		state.Truncated = true
	}
	return state, e
}
func (s *Store) ContextState(ctx context.Context, l core.Lease) (core.ContextState, error) {
	var state core.ContextState
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		if _, _, e := s.checkLease(ctx, tx, l); e != nil {
			return e
		}
		var e error
		state, e = readContextState(ctx, tx, l)
		return e
	})
	return state, e
}
func (s *Store) CommitCompaction(ctx context.Context, l core.Lease, v core.Compaction, response core.ModelResponse, expectedLastSeq string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		c, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if r.value.CancelRequested {
			return core.Conflict("RUN_CANCELING", "run is being canceled")
		}
		conflict := func() error {
			return core.Conflict("CONTEXT_CONFLICT", "context history, summary base or boundary changed")
		}
		var pending int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tool_invocations WHERE tenant_id=? AND run_id=? AND state<>'completed'", l.TenantID, l.RunID).Scan(&pending); e != nil {
			return e
		}
		if pending > 0 {
			return core.Conflict("PENDING_TOOLS", "cannot compact an unsettled tool batch")
		}
		state, e := readContextState(ctx, tx, l)
		if e != nil {
			return e
		}
		base := ""
		coveredBefore := int64(0)
		if state.Compaction != nil {
			base = state.Compaction.ID
			coveredBefore, _ = strconv.ParseInt(state.Compaction.CoveredUntilSeq, 10, 64)
		}
		covered, e := strconv.ParseInt(v.CoveredUntilSeq, 10, 64)
		if e != nil || covered <= coveredBefore || base != v.BaseCompactionID || state.LastMessageSeq != expectedLastSeq {
			return conflict()
		}
		var firstSeq int64
		var raw []byte
		e = tx.QueryRowContext(ctx, "SELECT seq,data FROM messages WHERE tenant_id=? AND conversation_id=? AND seq>? ORDER BY seq LIMIT 1", l.TenantID, l.ConversationID, covered).Scan(&firstSeq, &raw)
		if e != nil {
			return conflict()
		}
		var first core.Message
		if json.Unmarshal(raw, &first) != nil || fmt.Sprint(firstSeq) != v.FirstKeptSeq || first.Role == "tool" {
			return conflict()
		}
		policy, e := r.config.Context.Normalize(r.config.Model)
		if e != nil {
			return e
		}
		if strings.TrimSpace(v.Summary) == "" || len(v.Summary) > 1<<20 || v.EstimatedSummaryTokens > policy.SummaryTokens || v.EstimatedSummaryTokens == 0 && len(v.Summary) > policy.SummaryTokens || v.Summary != response.Text || response.FinishReason != "stop" || len(response.ToolCalls) > 0 {
			return core.Invalid("INVALID_SUMMARY", "summary must be complete and fit the configured budget")
		}
		res, e := tx.ExecContext(ctx, "UPDATE model_attempts SET status='succeeded',finished_at=?,response_json=? WHERE tenant_id=? AND run_id=? AND id=? AND status='running'", now(), jsonData(response), l.TenantID, l.RunID, v.ModelAttemptID)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return core.Conflict("ATTEMPT_CONFLICT", "summary attempt is not running")
		}
		v.TenantID = l.TenantID
		v.ConversationID = l.ConversationID
		v.RunID = l.RunID
		v.SourceConfigVersion = r.config.Version
		v.CreatedAt = now()
		v.Usage = response.Usage
		if _, e = tx.ExecContext(ctx, "INSERT INTO compactions (tenant_id,id,conversation_id,run_id,covered_until_seq,created_at,data) VALUES (?,?,?,?,?,?,?)", v.TenantID, v.ID, v.ConversationID, v.RunID, covered, v.CreatedAt, jsonData(v)); e != nil {
			return e
		}
		r.value.CompactionCount++
		r.value.SummaryAttemptCount = 0
		r.value.ForceContextCompaction = false
		addUsage(&r.value, response.Usage)
		if e = s.saveRun(ctx, tx, r); e != nil {
			return e
		}
		if e = s.appendEvent(ctx, tx, &c, l.RunID, "context.compacted", map[string]any{"compaction_id": v.ID, "covered_until_seq": v.CoveredUntilSeq, "first_kept_seq": v.FirstKeptSeq, "strategy_version": v.StrategyVersion}); e != nil {
			return e
		}
		if r.value.Trigger == "compaction" {
			return s.finishLocked(ctx, tx, &c, &r, l, "succeeded", nil)
		}
		return nil
	})
}

func (s *Store) MarkContextOverflow(ctx context.Context, l core.Lease) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		_, r, e := s.checkLease(ctx, tx, l)
		if e != nil {
			return e
		}
		if r.value.CancelRequested {
			return core.Conflict("RUN_CANCELING", "run is being canceled")
		}
		if r.value.ContextOverflowRecoveries >= 1 {
			return core.Conflict("MODEL_CONTEXT_OVERFLOW", "context overflow persisted after one compaction recovery")
		}
		r.value.ContextOverflowRecoveries++
		r.value.ForceContextCompaction = true
		return s.saveRun(ctx, tx, r)
	})
}
