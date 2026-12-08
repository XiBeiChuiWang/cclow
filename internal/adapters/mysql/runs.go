package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const runFields = `id,tenant_id,conversation_id,application_id,agent_id,initiated_user,kind,status,version,queue_seq,
 cancel_requested_at,created_at,payload`

// runPayload contains the results of runtime checkpoints. The run's identity,
// queue position, cancellation intent, and status are separate indexed facts.
type runPayload struct {
	Input                                    domain.Input
	StartedAt, EndedAt, PausedAt, DeadlineAt *time.Time
	PausedForSeconds                         int64
	UserMessageID                            string
	Result                                   *domain.Message
	Error, ErrorCode                         string
	Attempts                                 []domain.Attempt
	Tools                                    []domain.ToolCall
	Compactions                              int
	Files                                    []domain.File
	Origin                                   *domain.Origin
	Schedule                                 *domain.ScheduledRun
	Personal                                 *domain.PersonalScheduleIdentity
	ProjectUserID, UserIssuer                string
}

func encodeRun(r domain.Run) ([]byte, error) {
	var personal *domain.PersonalScheduleIdentity
	if r.Schedule != nil {
		personal = r.Schedule.Personal
	}
	return json.Marshal(runPayload{
		Input: r.Input, StartedAt: r.StartedAt, EndedAt: r.EndedAt, PausedAt: r.PausedAt, DeadlineAt: r.DeadlineAt,
		PausedForSeconds: r.PausedForSeconds, UserMessageID: r.UserMessageID, Result: r.Result,
		Error: r.Error, ErrorCode: r.ErrorCode, Attempts: r.Attempts, Tools: r.Tools, Compactions: r.Compactions, Files: r.Files, Origin: r.Origin, Schedule: r.Schedule,
		Personal: personal, ProjectUserID: r.ProjectUserID, UserIssuer: r.UserIssuer,
	})
}

func scanRun(row scanner) (domain.Run, error) {
	var r domain.Run
	var cancel sql.NullTime
	var raw []byte
	if err := row.Scan(&r.ID, &r.Tenant, &r.ConversationID, &r.App, &r.AgentID, &r.User, &r.Kind, &r.Status, &r.Version, &r.QueueSeq, &cancel, &r.CreatedAt, &raw); err != nil {
		return domain.Run{}, mapMissing(err)
	}
	var data runPayload
	if err := json.Unmarshal(raw, &data); err != nil {
		return domain.Run{}, err
	}
	r.CancelRequested = cancel.Valid
	r.Input, r.StartedAt, r.EndedAt, r.PausedAt, r.DeadlineAt = data.Input, data.StartedAt, data.EndedAt, data.PausedAt, data.DeadlineAt
	r.PausedForSeconds, r.UserMessageID, r.Result = data.PausedForSeconds, data.UserMessageID, data.Result
	r.Error, r.ErrorCode, r.Attempts, r.Tools = data.Error, data.ErrorCode, data.Attempts, data.Tools
	r.Compactions, r.Files, r.Origin = data.Compactions, data.Files, data.Origin
	r.Schedule = data.Schedule
	if r.Schedule != nil {
		r.Schedule.Personal = data.Personal
	}
	r.ProjectUserID, r.UserIssuer = data.ProjectUserID, data.UserIssuer
	return r, nil
}

func readRun(ctx context.Context, q queryer, tenant, id string, lock bool) (domain.Run, error) {
	query := "SELECT " + runFields + " FROM runs WHERE tenant_id=? AND id=?"
	if lock {
		query += " FOR UPDATE"
	}
	return scanRun(q.QueryRowContext(ctx, query, tenant, id))
}

func insertRun(ctx context.Context, tx *sql.Tx, r domain.Run) error {
	payload, err := encodeRun(r)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO runs (tenant_id,id,conversation_id,application_id,agent_id,initiated_user,kind,
  status,version,queue_seq,created_at,payload) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.Tenant, r.ID, r.ConversationID, r.App, r.AgentID, r.User, r.Kind, r.Status, r.Version, r.QueueSeq, r.CreatedAt, payload)
	return err
}

func writeRun(ctx context.Context, tx *sql.Tx, r domain.Run, now time.Time) error {
	payload, err := encodeRun(r)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE runs SET status=?,version=?,payload=?,
  cancel_requested_at=IF(?,COALESCE(cancel_requested_at,?),NULL) WHERE tenant_id=? AND id=?`,
		r.Status, r.Version, payload, r.CancelRequested, now, r.Tenant, r.ID)
	return err
}

func (s *Store) GetRun(ctx context.Context, p domain.Principal, id string) (domain.Run, error) {
	r, err := readRun(ctx, s.db, p.Tenant, id, false)
	if err != nil {
		return domain.Run{}, err
	}
	if _, err := s.GetConversation(ctx, p, r.ConversationID); err != nil {
		return domain.Run{}, err
	}
	return r, nil
}

func (s *Store) ListRuns(ctx context.Context, tenant string, limit int) ([]domain.Run, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+runFields+" FROM runs WHERE tenant_id=? ORDER BY created_at DESC,id DESC LIMIT ?", tenant, pageSize(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Run, 0)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// acceptedRun reconstructs the command response from the immutable input
// fields. Reading current execution state remains a separate operation.
func acceptedRun(r domain.Run) domain.Run {
	return domain.Run{ID: r.ID, Tenant: r.Tenant, ConversationID: r.ConversationID, AgentID: r.AgentID,
		App: r.App, User: r.User, Kind: r.Kind, Input: r.Input, Status: "queued", Version: 1, QueueSeq: r.QueueSeq, CreatedAt: r.CreatedAt, Origin: r.Origin}
}

func (s *Store) Submit(ctx context.Context, p domain.Principal, conversationID string, input domain.Input, kind, key string, origin *domain.Origin) (domain.Run, error) {
	if len(key) > 128 || kind == "" || len(p.Subject()) > 192 {
		return domain.Run{}, domain.ErrInvalid
	}
	digest, err := requestDigest(struct {
		Input  domain.Input
		Kind   string
		Origin *domain.Origin
	}{input, kind, origin})
	if err != nil {
		return domain.Run{}, err
	}
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.Run, error) {
		if err := ensureProjectNotRetired(ctx, tx, p.Tenant, true); err != nil {
			return domain.Run{}, err
		}
		if p.ProjectUserID != "" {
			if err := activeProjectUser(ctx, tx, p.Tenant, p.ProjectUserID); err != nil {
				return domain.Run{}, err
			}
		}
		c, err := readConversation(ctx, tx, p.Tenant, conversationID, true)
		if err != nil {
			return domain.Run{}, err
		}
		if err := checkOwner(c, p); err != nil {
			return domain.Run{}, err
		}
		idem := idempotency{p: p, operation: "run.submit", target: c.ID, key: key, digest: digest}
		existing, _, err := idem.reserve(ctx, tx)
		if err != nil {
			return domain.Run{}, err
		}
		if existing != "" {
			prior, err := readRun(ctx, tx, p.Tenant, existing, false)
			return acceptedRun(prior), err
		}
		if origin != nil {
			receipt, err := readInbox(ctx, tx, p.Tenant, origin.BindingID, origin.MessageID, true)
			if err != nil {
				return domain.Run{}, err
			}
			if c.Subject != channelSubject || p.App != channelApp(origin.BindingID) || receipt.Sender != p.User ||
				origin.ChatID != receipt.ChatID || receipt.conversationID.String != c.ID {
				return domain.Run{}, domain.ErrNotFound
			}
			if receipt.runID.Valid {
				prior, err := readRun(ctx, tx, p.Tenant, receipt.runID.String, false)
				if err != nil {
					return domain.Run{}, err
				}
				priorDigest, err := requestDigest(struct {
					Input  domain.Input
					Kind   string
					Origin *domain.Origin
				}{prior.Input, prior.Kind, prior.Origin})
				if err != nil {
					return domain.Run{}, err
				}
				if string(priorDigest) != string(digest) {
					return domain.Run{}, domain.ErrConflict
				}
				return acceptedRun(prior), idem.record(ctx, tx, prior.ID, true)
			}
			if receipt.closedAt.Valid {
				return domain.Run{}, domain.ErrConflict
			}
		}

		now, err := dbTime(ctx, tx)
		if err != nil {
			return domain.Run{}, err
		}
		run := domain.Run{ID: newID("run"), Tenant: c.Tenant, ConversationID: c.ID, App: c.App, User: p.User, AgentID: c.AgentID,
			Kind: kind, Input: input, Status: "queued", Version: 1, CreatedAt: now, Origin: origin,
			ProjectUserID: p.ProjectUserID, UserIssuer: p.UserIssuer}
		if err := enqueueRun(ctx, tx, &c, &run, now); err != nil {
			return domain.Run{}, err
		}
		if err := idem.record(ctx, tx, run.ID, true); err != nil {
			return domain.Run{}, err
		}
		if origin != nil {
			if err := acceptInboxRun(ctx, tx, run, now); err != nil {
				return domain.Run{}, err
			}
		}
		return run, nil
	})
}

func enqueueRun(ctx context.Context, tx *sql.Tx, c *conversationRow, run *domain.Run, now time.Time) error {
	c.lastRunSeq++
	run.QueueSeq = c.lastRunSeq
	if err := insertRun(ctx, tx, *run); err != nil {
		return err
	}
	c.QueueDepth++
	if c.HeadRunID == "" {
		c.HeadRunID = run.ID
	}
	if err := appendStatus(ctx, tx, c, *run, now); err != nil {
		return err
	}
	return writeConversation(ctx, tx, *c)
}

func lockRunConversation(ctx context.Context, tx *sql.Tx, tenant, id string) (conversationRow, domain.Run, error) {
	// Read the immutable relationship without a lock so all writers acquire the
	// conversation lock before any run lock.
	var conversationID string
	if err := tx.QueryRowContext(ctx, "SELECT conversation_id FROM runs WHERE tenant_id=? AND id=?", tenant, id).Scan(&conversationID); err != nil {
		return conversationRow{}, domain.Run{}, mapMissing(err)
	}
	c, err := readConversation(ctx, tx, tenant, conversationID, true)
	if err != nil {
		return conversationRow{}, domain.Run{}, err
	}
	r, err := readRun(ctx, tx, tenant, id, true)
	return c, r, err
}

func (s *Store) Cancel(ctx context.Context, p domain.Principal, id string) (domain.Run, error) {
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.Run, error) {
		c, run, err := lockRunConversation(ctx, tx, p.Tenant, id)
		if err != nil {
			return domain.Run{}, err
		}
		if err := checkOwner(c, p); err != nil {
			return domain.Run{}, err
		}
		paused := run.Status == "needs_attention"
		if domain.Terminal(run.Status) || (run.CancelRequested && !paused) {
			return run, nil
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return domain.Run{}, err
		}
		run.Version++
		run.CancelRequested = true
		if paused {
			if err := cancelPausedTools(ctx, tx, &c, &run, now); err != nil {
				return domain.Run{}, err
			}
		}
		if run.Status == "queued" || paused {
			run.Status = "canceled"
			run.EndedAt = &now
		}
		if err := writeRun(ctx, tx, run, now); err != nil {
			return domain.Run{}, err
		}
		if domain.Terminal(run.Status) {
			if err := c.closeRun(ctx, tx, run); err != nil {
				return domain.Run{}, err
			}
			if err := queueRunDelivery(ctx, tx, run, now); err != nil {
				return domain.Run{}, err
			}
		}
		if err := appendStatus(ctx, tx, &c, run, now); err != nil {
			return domain.Run{}, err
		}
		return run, writeConversation(ctx, tx, c)
	})
}

func cancelPausedTools(ctx context.Context, tx *sql.Tx, conversation *conversationRow, run *domain.Run, now time.Time) error {
	if run.PausedAt != nil && now.After(*run.PausedAt) {
		run.PausedForSeconds += int64(now.Sub(*run.PausedAt) / time.Second)
	}
	run.PausedAt = nil
	for i, call := range run.Tools {
		switch call.State {
		case "unknown":
			// Complete the transcript pair while keeping the original evidence
			// and unknown outcome in the run's tool record.
			call.Result = "任务已取消，工具结果未确认。"
		case "pending":
			call.State, call.Result = "skipped", "未执行：任务已取消。"
			run.Tools[i] = call
		default:
			continue
		}
		if err := commitToolMessage(ctx, tx, conversation, *run, call, now); err != nil {
			return err
		}
	}
	return nil
}

type messageProperties struct {
	ToolID      string
	Tools       []domain.ToolCall
	Attachments []domain.Attachment
}

func appendMessage(ctx context.Context, tx *sql.Tx, c *conversationRow, r domain.Run, m domain.Message, now time.Time) (domain.Message, error) {
	if m.ID == "" {
		m.ID = newID("msg")
	}
	c.MessageSeq++
	m.Seq, m.CreatedAt, m.RunID = c.MessageSeq, now, r.ID
	props, err := json.Marshal(messageProperties{m.ToolID, m.Tools, m.Attachments})
	if err != nil {
		return domain.Message{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO messages (tenant_id,conversation_id,run_id,id,seq,role,content_text,properties,created_at)
  VALUES (?,?,?,?,?,?,?,?,?)`, c.Tenant, c.ID, r.ID, m.ID, m.Seq, m.Role, m.Text, props, m.CreatedAt)
	if err != nil {
		return domain.Message{}, err
	}
	err = appendEvent(ctx, tx, c, r.ID, domain.Event{Type: "message.committed", Data: map[string]any{
		"message_id": m.ID, "seq": m.Seq, "role": m.Role,
	}}, now)
	return m, err
}

func appendEvent(ctx context.Context, tx *sql.Tx, c *conversationRow, runID string, e domain.Event, now time.Time) error {
	payload, err := json.Marshal(e.Data)
	if err != nil {
		return err
	}
	c.EventSeq++
	_, err = tx.ExecContext(ctx, `INSERT INTO conversation_events (tenant_id,conversation_id,seq,run_id,type,payload,created_at)
  VALUES (?,?,?,?,?,?,?)`, c.Tenant, c.ID, c.EventSeq, runID, e.Type, payload, now)
	return err
}

func appendStatus(ctx context.Context, tx *sql.Tx, c *conversationRow, r domain.Run, now time.Time) error {
	return appendEvent(ctx, tx, c, r.ID, domain.Event{Type: "run.status_changed", Data: map[string]any{
		"status": r.Status, "cancel_requested": r.CancelRequested, "error_code": r.ErrorCode,
	}}, now)
}

const messageFields = `id,run_id,seq,role,content_text,properties,created_at`

func readMessages(ctx context.Context, q queryer, query string, args ...any) ([]domain.Message, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Message, 0)
	for rows.Next() {
		var m domain.Message
		var props messageProperties
		var raw []byte
		if err := rows.Scan(&m.ID, &m.RunID, &m.Seq, &m.Role, &m.Text, &raw, &m.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &props); err != nil {
			return nil, err
		}
		m.ToolID, m.Tools, m.Attachments = props.ToolID, props.Tools, props.Attachments
		result = append(result, m)
	}
	return result, rows.Err()
}

func (s *Store) Messages(ctx context.Context, p domain.Principal, conversationID string, through int64, limit int) ([]domain.Message, error) {
	c, err := s.GetConversation(ctx, p, conversationID)
	if err != nil {
		return nil, err
	}
	if through < -1 {
		return nil, domain.ErrInvalid
	}
	if through == -1 || through > c.MessageSeq {
		through = c.MessageSeq
	}
	return readMessages(ctx, s.db, `SELECT `+messageFields+` FROM
  (SELECT `+messageFields+` FROM messages WHERE tenant_id=? AND conversation_id=? AND seq<=?
   ORDER BY seq DESC LIMIT ?) AS page ORDER BY seq`, p.Tenant, conversationID, through, pageSize(limit))
}

func (s *Store) Events(ctx context.Context, p domain.Principal, conversationID string, after int64, limit int) ([]domain.Event, error) {
	c, err := s.GetConversation(ctx, p, conversationID)
	if err != nil {
		return nil, err
	}
	if after < 0 || after > c.EventSeq {
		return nil, domain.ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT seq,run_id,type,payload,created_at FROM conversation_events
  WHERE tenant_id=? AND conversation_id=? AND seq>? ORDER BY seq LIMIT ?`, p.Tenant, conversationID, after, pageSize(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Event, 0)
	for rows.Next() {
		var e domain.Event
		var raw []byte
		if err := rows.Scan(&e.Seq, &e.RunID, &e.Type, &raw, &e.At); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &e.Data); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}

func (s *Store) History(ctx context.Context, tenant, conversationID string) ([]domain.Message, domain.Summary, error) {
	type history struct {
		messages []domain.Message
		summary  domain.Summary
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, domain.Summary{}, err
	}
	defer tx.Rollback()
	if _, err := readConversation(ctx, tx, tenant, conversationID, false); err != nil {
		return nil, domain.Summary{}, err
	}
	var result history
	err = tx.QueryRowContext(ctx, `SELECT through_seq,content_text FROM summaries
  WHERE tenant_id=? AND conversation_id=? ORDER BY through_seq DESC LIMIT 1`, tenant, conversationID).Scan(&result.summary.Through, &result.summary.Text)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, domain.Summary{}, err
	}
	result.messages, err = readMessages(ctx, tx, "SELECT "+messageFields+" FROM messages WHERE tenant_id=? AND conversation_id=? ORDER BY seq", tenant, conversationID)
	if err != nil {
		return nil, domain.Summary{}, err
	}
	if err := tx.Commit(); err != nil {
		return nil, domain.Summary{}, err
	}
	return result.messages, result.summary, nil
}
