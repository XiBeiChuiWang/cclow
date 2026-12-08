package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type queueCandidate struct{ tenant, conversation string }

func (s *Store) Claim(ctx context.Context, owner string, ttl time.Duration) (domain.Lease, domain.Run, error) {
	if owner == "" || ttl < time.Microsecond {
		return domain.Lease{}, domain.Run{}, domain.ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.tenant_id,c.id FROM conversations c
  JOIN runs r ON r.tenant_id=c.tenant_id AND r.id=c.head_run_id
  WHERE r.status IN ('running','queued') AND (c.lease_expires_at IS NULL OR c.lease_expires_at<=UTC_TIMESTAMP(6))
  ORDER BY r.created_at,c.tenant_id,c.id LIMIT 64`)
	if err != nil {
		return domain.Lease{}, domain.Run{}, err
	}
	var candidates []queueCandidate
	for rows.Next() {
		var c queueCandidate
		if err := rows.Scan(&c.tenant, &c.conversation); err != nil {
			rows.Close()
			return domain.Lease{}, domain.Run{}, err
		}
		candidates = append(candidates, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return domain.Lease{}, domain.Run{}, err
	}
	for _, candidate := range candidates {
		result, err := s.claimConversation(ctx, candidate, owner, ttl)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && result.run.ID == "") {
			continue
		}
		return result.lease, result.run, err
	}
	return domain.Lease{}, domain.Run{}, domain.ErrNotFound
}

type claimed struct {
	lease domain.Lease
	run   domain.Run
}

func (s *Store) claimConversation(ctx context.Context, candidate queueCandidate, owner string, ttl time.Duration) (claimed, error) {
	return transaction(ctx, s.db, func(tx *sql.Tx) (claimed, error) {
		retired, err := projectRetired(ctx, tx, candidate.tenant, true)
		if err != nil {
			return claimed{}, err
		}
		c, err := scanConversation(tx.QueryRowContext(ctx, "SELECT "+conversationFields+" FROM conversations WHERE tenant_id=? AND id=? FOR UPDATE SKIP LOCKED",
			candidate.tenant, candidate.conversation))
		if err != nil {
			return claimed{}, err
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return claimed{}, err
		}
		if c.HeadRunID == "" || (c.expires.Valid && c.expires.Time.After(now)) {
			return claimed{}, domain.ErrNotFound
		}
		run, err := readRun(ctx, tx, c.Tenant, c.HeadRunID, true)
		if err != nil {
			return claimed{}, err
		}
		if run.Status != "running" && run.Status != "queued" {
			return claimed{}, domain.ErrNotFound
		}
		if retired && run.Status == "queued" {
			return claimed{}, failRetiredRun(ctx, tx, &c, run, now)
		}
		c.epoch++
		c.leaseOwner = sql.NullString{String: owner, Valid: true}
		c.expires = sql.NullTime{Time: now.Add(ttl), Valid: true}
		lease := domain.Lease{Tenant: c.Tenant, ConversationID: c.ID, RunID: run.ID, Owner: owner, Epoch: c.epoch}
		firstClaim := run.Status == "queued"
		if firstClaim {
			run.Status = "running"
			run.StartedAt = &now
			if run.Kind != "compaction" {
				message, err := appendMessage(ctx, tx, &c, run, domain.Message{Role: "user", Text: run.Input.Text, Attachments: run.Input.Attachments}, now)
				if err != nil {
					return claimed{}, err
				}
				run.UserMessageID = message.ID
			}
		}
		if run.DeadlineAt == nil {
			seconds, err := runBudget(ctx, tx, run.Tenant, run.AgentID)
			if err != nil {
				return claimed{}, err
			}
			started := now
			if run.StartedAt != nil {
				started = *run.StartedAt
			}
			deadline := started.Add(time.Duration(seconds) * time.Second)
			run.DeadlineAt = &deadline
			run.Version++
			if err := writeRun(ctx, tx, run, now); err != nil {
				return claimed{}, err
			}
		}
		if firstClaim {
			if err := appendStatus(ctx, tx, &c, run, now); err != nil {
				return claimed{}, err
			}
		}
		return claimed{lease, run}, writeConversation(ctx, tx, c)
	})
}

func failRetiredRun(ctx context.Context, tx *sql.Tx, c *conversationRow, run domain.Run, now time.Time) error {
	run.Version++
	run.Status, run.ErrorCode, run.Error = "failed", "PROJECT_RETIRED", "Project is retired"
	run.EndedAt = &now
	if err := writeRun(ctx, tx, run, now); err != nil {
		return err
	}
	if err := c.closeRun(ctx, tx, run); err != nil {
		return err
	}
	if err := appendStatus(ctx, tx, c, run, now); err != nil {
		return err
	}
	return writeConversation(ctx, tx, *c)
}

func runBudget(ctx context.Context, tx *sql.Tx, tenant, id string) (int, error) {
	const defaultSeconds = 300
	agent, err := enabledAgent(ctx, tx, tenant, id)
	if errors.Is(err, domain.ErrNotFound) {
		// Unavailable Agents are still claimable so the worker can settle
		// the run with a configuration error and release the queue.
		return defaultSeconds, nil
	}
	if err != nil {
		return 0, err
	}
	var config domain.Agent
	if err := json.Unmarshal(agent.Data, &config); err != nil {
		return defaultSeconds, nil
	}
	if seconds := config.Policy.MaxSeconds; seconds > 0 && seconds <= 86400 {
		return seconds, nil
	}
	return defaultSeconds, nil
}

func (s *Store) Renew(ctx context.Context, lease domain.Lease, ttl time.Duration) error {
	if lease.Owner == "" || ttl < time.Microsecond {
		return domain.ErrInvalid
	}
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		c, err := readConversation(ctx, tx, lease.Tenant, lease.ConversationID, true)
		if errors.Is(err, domain.ErrNotFound) {
			err = domain.ErrLease
		}
		if err != nil {
			return struct{}{}, err
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return struct{}{}, err
		}
		if !c.owns(lease, now) {
			return struct{}{}, domain.ErrLease
		}
		c.expires.Time = now.Add(ttl)
		return struct{}{}, writeConversation(ctx, tx, c)
	})
	return err
}

func validStepStatus(status string) bool {
	return status == "running" || status == "needs_attention" || domain.Terminal(status)
}

func (s *Store) Step(ctx context.Context, lease domain.Lease, proposed domain.Run, messages []domain.Message, events []domain.Event, summary *domain.Summary) (domain.Run, error) {
	if !validStepStatus(proposed.Status) {
		return domain.Run{}, domain.ErrInvalid
	}
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.Run, error) {
		return step(ctx, tx, lease, proposed, messages, events, summary, false)
	})
}

// ConfigurationVersion identifies the committed catalog state used to validate a tool.
func (s *Store) ConfigurationVersion(ctx context.Context) (int64, error) {
	var version int64
	err := s.db.QueryRowContext(ctx, `SELECT version FROM configuration_epoch WHERE id=1`).Scan(&version)
	return version, err
}

// GrantTool records a start permit only while the observed catalog state is current.
func (s *Store) GrantTool(ctx context.Context, lease domain.Lease, proposed domain.Run, event domain.Event, expectedConfig int64) (domain.Run, error) {
	if proposed.Status != "running" {
		return domain.Run{}, domain.ErrInvalid
	}
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.Run, error) {
		var version int64
		err := tx.QueryRowContext(ctx, `SELECT version FROM configuration_epoch WHERE id=1 FOR SHARE`).Scan(&version)
		if err != nil {
			return domain.Run{}, err
		}
		if version != expectedConfig {
			return domain.Run{}, domain.ErrConfigurationChanged
		}
		retired, err := projectRetired(ctx, tx, lease.Tenant, false)
		if err != nil {
			return domain.Run{}, err
		}
		if retired {
			return domain.Run{}, fmt.Errorf("%w: project is retired", domain.ErrConflict)
		}
		return step(ctx, tx, lease, proposed, nil, []domain.Event{event}, nil, true)
	})
}

func step(ctx context.Context, tx *sql.Tx, lease domain.Lease, proposed domain.Run, messages []domain.Message, events []domain.Event, summary *domain.Summary, grantingTool bool) (domain.Run, error) {
	c, err := readConversation(ctx, tx, lease.Tenant, lease.ConversationID, true)
	if errors.Is(err, domain.ErrNotFound) {
		err = domain.ErrLease
	}
	if err != nil {
		return domain.Run{}, err
	}
	now, err := dbTime(ctx, tx)
	if err != nil {
		return domain.Run{}, err
	}
	originalExpiry := c.expires.Time
	if !c.owns(lease, now) {
		return domain.Run{}, domain.ErrLease
	}
	current, err := readRun(ctx, tx, c.Tenant, lease.RunID, true)
	if err != nil {
		return domain.Run{}, err
	}
	if current.Status != "running" || proposed.ID != current.ID || proposed.Version != current.Version ||
		(grantingTool && current.CancelRequested) {
		return domain.Run{}, domain.ErrConflict
	}

	run := proposed
	run.ID, run.Tenant, run.ConversationID, run.App, run.User = current.ID, current.Tenant, current.ConversationID, current.App, current.User
	run.AgentID, run.Kind, run.Input, run.Origin = current.AgentID, current.Kind, current.Input, current.Origin
	run.ProjectUserID, run.UserIssuer, run.Schedule = current.ProjectUserID, current.UserIssuer, current.Schedule
	run.QueueSeq, run.CreatedAt, run.StartedAt, run.UserMessageID = current.QueueSeq, current.CreatedAt, current.StartedAt, current.UserMessageID
	run.DeadlineAt = current.DeadlineAt
	run.PausedAt, run.PausedForSeconds, run.EndedAt = current.PausedAt, current.PausedForSeconds, current.EndedAt
	run.CancelRequested = current.CancelRequested
	run.Version++
	if run.CancelRequested && domain.Terminal(run.Status) {
		// Tool results and attempts remain available after cancellation. A late
		// final assistant answer is dropped when intent already won the race.
		run.Status = "canceled"
		run.Error, run.ErrorCode = "", ""
		run.Result = nil
	}
	if run.Status == "needs_attention" {
		run.PausedAt = &now
		c.releaseLease()
	}

	if summary != nil {
		if err := appendSummary(ctx, tx, c, run, *summary, now); err != nil {
			return domain.Run{}, err
		}
	}

	var result *domain.Message
	for _, m := range messages {
		if run.Status == "canceled" && m.Role == "assistant" && len(m.Tools) == 0 {
			continue
		}
		committed, err := appendMessage(ctx, tx, &c, run, m, now)
		if err != nil {
			return domain.Run{}, err
		}
		if run.Result != nil && m.ID == run.Result.ID && m.Role == "assistant" && m.Text == run.Result.Text {
			result = &committed
		}
	}
	if run.Result != nil && (run.Status != "succeeded" || result == nil) {
		return domain.Run{}, domain.ErrInvalid
	}
	run.Result = result

	for _, event := range events {
		switch event.Type {
		case "message.committed", "run.status_changed", "assistant.text_delta":
			continue
		}
		if err := appendEvent(ctx, tx, &c, run.ID, event, now); err != nil {
			return domain.Run{}, err
		}
	}
	if current.Status != run.Status {
		if err := appendStatus(ctx, tx, &c, run, now); err != nil {
			return domain.Run{}, err
		}
	}
	if domain.Terminal(run.Status) {
		run.EndedAt = &now
		if err := c.closeRun(ctx, tx, run); err != nil {
			return domain.Run{}, err
		}
	}
	if err := writeRun(ctx, tx, run, now); err != nil {
		return domain.Run{}, err
	}
	if err := queueRunDelivery(ctx, tx, run, now); err != nil {
		return domain.Run{}, err
	}
	if err := writeConversation(ctx, tx, c); err != nil {
		return domain.Run{}, err
	}

	verifiedAt, err := dbTime(ctx, tx)
	if err != nil {
		return domain.Run{}, err
	}
	if !originalExpiry.After(verifiedAt) {
		return domain.Run{}, domain.ErrLease
	}
	return run, nil
}

func appendSummary(ctx context.Context, tx *sql.Tx, c conversationRow, run domain.Run, summary domain.Summary, now time.Time) error {
	if summary.Through <= 0 || summary.Through > c.MessageSeq || summary.Text == "" {
		return domain.ErrInvalid
	}
	var previous int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(through_seq),0) FROM summaries WHERE tenant_id=? AND conversation_id=?`, c.Tenant, c.ID).Scan(&previous); err != nil {
		return err
	}
	if summary.Through <= previous {
		return domain.ErrConflict
	}
	// A summary can cover a declared tool call only if its result is also
	// inside the summarized message range.
	messages, err := readMessages(ctx, tx, "SELECT "+messageFields+" FROM messages WHERE tenant_id=? AND conversation_id=? AND seq>? AND seq<=? ORDER BY seq", c.Tenant, c.ID, previous, summary.Through)
	if err != nil {
		return err
	}
	pending := make(map[string]struct{})
	for _, message := range messages {
		for _, call := range message.Tools {
			pending[message.RunID+"\x00"+call.ID] = struct{}{}
		}
		if message.Role == "tool" {
			delete(pending, message.RunID+"\x00"+message.ToolID)
		}
	}
	if len(pending) > 0 {
		return domain.ErrConflict
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO summaries (tenant_id,conversation_id,through_seq,run_id,content_text,created_at) VALUES (?,?,?,?,?,?)`,
		c.Tenant, c.ID, summary.Through, run.ID, summary.Text, now)
	return err
}

func (s *Store) Resolve(ctx context.Context, tenant, id, callID string, resolution domain.Resolution) (domain.Run, error) {
	switch resolution.Outcome {
	case "success":
		resolution.Outcome = "succeeded"
	case "failure":
		resolution.Outcome = "failed"
	}
	if (resolution.Outcome != "succeeded" && resolution.Outcome != "failed") || callID == "" ||
		strings.TrimSpace(resolution.Reason) == "" || strings.TrimSpace(resolution.Actor) == "" {
		return domain.Run{}, domain.ErrInvalid
	}
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.Run, error) {
		c, run, err := lockRunConversation(ctx, tx, tenant, id)
		if err != nil {
			return domain.Run{}, err
		}
		old, response, err := readResolution(ctx, tx, tenant, id, callID)
		if err == nil {
			if old != resolution {
				return domain.Run{}, domain.ErrConflict
			}
			var original domain.Run
			if err := json.Unmarshal(response, &original); err != nil {
				return domain.Run{}, err
			}
			original.App, original.User = run.App, run.User
			return original, nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return domain.Run{}, err
		}
		if run.Status != "needs_attention" || c.HeadRunID != run.ID {
			return domain.Run{}, domain.ErrConflict
		}
		index := -1
		for i, call := range run.Tools {
			if call.ID == callID && call.State == "unknown" {
				index = i
				break
			}
		}
		if index < 0 {
			return domain.Run{}, domain.ErrConflict
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return domain.Run{}, err
		}
		if run.PausedAt != nil && now.After(*run.PausedAt) {
			run.PausedForSeconds += int64(now.Sub(*run.PausedAt) / time.Second)
		}
		run.PausedAt = nil
		run.Status = "running"
		run.Error, run.ErrorCode = "", ""
		run.Version++
		c.releaseLease()
		publicResult := resolution.Result
		if strings.TrimSpace(publicResult) == "" {
			publicResult = "已确认工具调用成功。"
			if resolution.Outcome == "failed" {
				publicResult = "已确认工具调用失败。"
			}
		}
		run.Tools[index].State = resolution.Outcome
		run.Tools[index].Result = publicResult
		if err := commitToolMessage(ctx, tx, &c, run, run.Tools[index], now); err != nil {
			return domain.Run{}, err
		}
		if resolution.Outcome == "failed" {
			for i := index + 1; i < len(run.Tools); i++ {
				if run.Tools[i].State != "pending" {
					continue
				}
				run.Tools[i].State, run.Tools[i].Result = "skipped", "前一条工具调用已确认失败。"
				if err := commitToolMessage(ctx, tx, &c, run, run.Tools[i], now); err != nil {
					return domain.Run{}, err
				}
			}
		}
		if err := appendEvent(ctx, tx, &c, run.ID, domain.Event{Type: "tool.resolved", Data: map[string]any{
			"call_id": callID, "status": resolution.Outcome,
		}}, now); err != nil {
			return domain.Run{}, err
		}
		if err := appendStatus(ctx, tx, &c, run, now); err != nil {
			return domain.Run{}, err
		}
		if err := writeRun(ctx, tx, run, now); err != nil {
			return domain.Run{}, err
		}
		if err := writeConversation(ctx, tx, c); err != nil {
			return domain.Run{}, err
		}
		response, err = json.Marshal(run)
		if err != nil {
			return domain.Run{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO resolutions (tenant_id,run_id,call_id,decision,evidence,result,actor,response,created_at)
			VALUES (?,?,?,?,?,?,?,?,?)`, tenant, id, callID, resolution.Outcome, resolution.Reason, resolution.Result, resolution.Actor, response, now)
		return run, err
	})
}

// LookupResolution returns private administrative evidence for one tool call.
func (s *Store) LookupResolution(ctx context.Context, tenant, run, call string) (domain.Resolution, error) {
	resolution, _, err := readResolution(ctx, s.db, tenant, run, call)
	return resolution, err
}

func readResolution(ctx context.Context, q queryer, tenant, run, call string) (domain.Resolution, []byte, error) {
	var resolution domain.Resolution
	var response []byte
	err := q.QueryRowContext(ctx, `SELECT decision,evidence,COALESCE(result,''),actor,response FROM resolutions
		WHERE tenant_id=? AND run_id=? AND call_id=?`, tenant, run, call).Scan(&resolution.Outcome, &resolution.Reason, &resolution.Result, &resolution.Actor, &response)
	return resolution, response, mapMissing(err)
}

func commitToolMessage(ctx context.Context, tx *sql.Tx, c *conversationRow, run domain.Run, call domain.ToolCall, now time.Time) error {
	if _, err := appendMessage(ctx, tx, c, run, domain.Message{Role: "tool", ToolID: call.ID, Text: call.Result}, now); err != nil {
		return err
	}
	return appendEvent(ctx, tx, c, run.ID, domain.Event{Type: "tool.status_changed", Data: map[string]any{
		"call_id": call.ID, "tool": call.Name, "status": call.State,
	}}, now)
}
