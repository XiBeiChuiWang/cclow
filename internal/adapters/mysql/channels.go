package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type inboxRow struct {
	application.Inbox
	seq                   int64
	conversationID, runID sql.NullString
	closedAt, nextAttempt sql.NullTime
	attempts              int
}

const inboxFields = `tenant_id,binding_id,message_id,chat_id,sender,kind,content_text,raw_payload,seq,conversation_id,run_id,closed_at,next_attempt_at,attempts`

func scanInbox(row scanner) (inboxRow, error) {
	var in inboxRow
	err := row.Scan(&in.Tenant, &in.BindingID, &in.MessageID, &in.ChatID, &in.Sender, &in.Kind, &in.Text, &in.Payload, &in.seq, &in.conversationID, &in.runID, &in.closedAt, &in.nextAttempt, &in.attempts)
	return in, mapMissing(err)
}

func readInbox(ctx context.Context, q queryer, tenant, binding, id string, lock bool) (inboxRow, error) {
	query := "SELECT " + inboxFields + " FROM inbox WHERE tenant_id=? AND binding_id=? AND message_id=?"
	if lock {
		query += " FOR UPDATE"
	}
	return scanInbox(q.QueryRowContext(ctx, query, tenant, binding, id))
}

func channelApp(binding string) string { return "feishu:" + binding }

func lockChannelContext(ctx context.Context, tx *sql.Tx, in application.Inbox) (sql.NullString, error) {
	_, err := tx.ExecContext(ctx, `INSERT INTO channel_contexts (tenant_id,binding_id,chat_id) VALUES (?,?,?)
  ON DUPLICATE KEY UPDATE chat_id=chat_id`, in.Tenant, in.BindingID, in.ChatID)
	if err != nil {
		return sql.NullString{}, err
	}
	var conversationID sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT conversation_id FROM channel_contexts
   WHERE tenant_id=? AND binding_id=? AND chat_id=? FOR UPDATE`, in.Tenant, in.BindingID, in.ChatID).Scan(&conversationID)
	return conversationID, err
}

func (s *Store) PutInbox(ctx context.Context, in application.Inbox) (bool, error) {
	if in.Tenant == "" || in.BindingID == "" || in.MessageID == "" || in.ChatID == "" || len(in.MessageID) > 256 || len(in.ChatID) > 256 || len(in.Sender) > 192 {
		return false, domain.ErrInvalid
	}
	return transaction(ctx, s.db, func(tx *sql.Tx) (bool, error) {
		if err := ensureProjectNotRetired(ctx, tx, in.Tenant, true); err != nil {
			return false, err
		}
		if _, err := lockChannelContext(ctx, tx, in); err != nil {
			return false, err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO inbox
   (tenant_id,binding_id,message_id,chat_id,sender,kind,content_text,raw_payload,received_at)
   VALUES (?,?,?,?,?,?,?,?,UTC_TIMESTAMP(6))`, in.Tenant, in.BindingID, in.MessageID, in.ChatID, in.Sender, in.Kind, in.Text, in.Payload)
		if duplicate(err) {
			return false, nil
		}
		return err == nil, err
	})
}

func (s *Store) InboxPending(ctx context.Context, limit int) ([]application.Inbox, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+inboxFields+` FROM inbox i WHERE i.closed_at IS NULL
  AND (i.next_attempt_at IS NULL OR i.next_attempt_at<=UTC_TIMESTAMP(6)) AND NOT EXISTS(
  SELECT 1 FROM inbox earlier WHERE earlier.tenant_id=i.tenant_id AND earlier.binding_id=i.binding_id
  AND earlier.chat_id=i.chat_id AND earlier.seq<i.seq AND earlier.closed_at IS NULL)
  ORDER BY i.seq LIMIT ?`, pageSize(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]application.Inbox, 0)
	for rows.Next() {
		row, err := scanInbox(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, row.Inbox)
	}
	return result, rows.Err()
}

func (s *Store) CloseInbox(ctx context.Context, in application.Inbox) error {
	_, err := s.db.ExecContext(ctx, `UPDATE inbox SET closed_at=COALESCE(closed_at,UTC_TIMESTAMP(6))
  WHERE tenant_id=? AND binding_id=? AND message_id=?`, in.Tenant, in.BindingID, in.MessageID)
	return err
}

// RetryInbox backs off a transient failure and retains the receipt after its retries are exhausted.
func (s *Store) RetryInbox(ctx context.Context, in application.Inbox, detail string) error {
	return s.failInbox(ctx, in, detail, false)
}

// RejectInbox closes a permanently invalid receipt with a caller-supplied public reply.
func (s *Store) RejectInbox(ctx context.Context, in application.Inbox, detail string) error {
	return s.failInbox(ctx, in, detail, true)
}

func (s *Store) failInbox(ctx context.Context, in application.Inbox, detail string, permanent bool) error {
	const maxAttempts = 5
	const genericReply = "暂时无法处理该消息。"
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		row, err := readInbox(ctx, tx, in.Tenant, in.BindingID, in.MessageID, true)
		if err != nil {
			return struct{}{}, err
		}
		if row.closedAt.Valid {
			return struct{}{}, nil
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return struct{}{}, err
		}
		if !permanent && row.nextAttempt.Valid && row.nextAttempt.Time.After(now) {
			return struct{}{}, nil
		}
		attempt := row.attempts + 1
		if !permanent && attempt < maxAttempts {
			next := now.Add(time.Second * time.Duration(1<<attempt))
			_, err = tx.ExecContext(ctx, `UPDATE inbox SET attempts=?,next_attempt_at=?,last_error=? WHERE seq=?`, attempt, next, detail, row.seq)
			return struct{}{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE inbox SET attempts=?,next_attempt_at=NULL,last_error=?,failed_at=?,closed_at=?
			WHERE seq=?`, attempt, detail, now, now, row.seq); err != nil {
			return struct{}{}, err
		}
		reply := genericReply
		if permanent && strings.TrimSpace(detail) != "" {
			reply = detail
		}
		err = putDelivery(ctx, tx, application.Delivery{Tenant: row.Tenant, BindingID: row.BindingID, MessageID: row.MessageID,
			Kind: "final", Text: reply, State: "queued"}, now)
		return struct{}{}, err
	})
	return err
}

const newConversationConfirmation = "已开始新会话。"

func (s *Store) ChannelConversation(ctx context.Context, in application.Inbox, agent string, forceNew bool) (domain.Conversation, error) {
	if agent == "" {
		return domain.Conversation{}, domain.ErrInvalid
	}
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.Conversation, error) {
		if err := ensureProjectNotRetired(ctx, tx, in.Tenant, true); err != nil {
			return domain.Conversation{}, err
		}
		stored, err := readInbox(ctx, tx, in.Tenant, in.BindingID, in.MessageID, false)
		if err != nil {
			return domain.Conversation{}, err
		}
		if stored.ChatID != in.ChatID {
			return domain.Conversation{}, domain.ErrNotFound
		}
		mapped, err := lockChannelContext(ctx, tx, stored.Inbox)
		if err != nil {
			return domain.Conversation{}, err
		}
		stored, err = readInbox(ctx, tx, in.Tenant, in.BindingID, in.MessageID, true)
		if err != nil {
			return domain.Conversation{}, err
		}
		if stored.conversationID.Valid {
			c, err := readConversation(ctx, tx, in.Tenant, stored.conversationID.String, false)
			return c.Conversation, err
		}
		if stored.closedAt.Valid {
			return domain.Conversation{}, domain.ErrConflict
		}
		var earliest int64
		err = tx.QueryRowContext(ctx, `SELECT seq FROM inbox WHERE tenant_id=? AND binding_id=? AND chat_id=? AND closed_at IS NULL
   ORDER BY seq LIMIT 1`, stored.Tenant, stored.BindingID, stored.ChatID).Scan(&earliest)
		if err != nil {
			return domain.Conversation{}, err
		}
		if earliest != stored.seq {
			return domain.Conversation{}, domain.ErrConflict
		}

		var c domain.Conversation
		if !forceNew && mapped.Valid {
			existing, err := readConversation(ctx, tx, in.Tenant, mapped.String, false)
			if err != nil {
				return domain.Conversation{}, err
			}
			if existing.AgentID == agent {
				c = existing.Conversation
			}
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return domain.Conversation{}, err
		}
		if c.ID == "" {
			if _, err := enabledAgent(ctx, tx, in.Tenant, agent); err != nil {
				return domain.Conversation{}, err
			}
			c = domain.Conversation{ID: newID("conv"), Tenant: in.Tenant, App: channelApp(in.BindingID), Subject: channelSubject, AgentID: agent, CreatedAt: now}
			if err := insertConversation(ctx, tx, c); err != nil {
				return domain.Conversation{}, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE channel_contexts SET conversation_id=? WHERE tenant_id=? AND binding_id=? AND chat_id=?`,
				c.ID, in.Tenant, in.BindingID, in.ChatID); err != nil {
				return domain.Conversation{}, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE inbox SET conversation_id=?,closed_at=IF(?,?,closed_at) WHERE seq=?`, c.ID, forceNew, now, stored.seq); err != nil {
			return domain.Conversation{}, err
		}
		if forceNew {
			err = putDelivery(ctx, tx, application.Delivery{Tenant: in.Tenant, BindingID: in.BindingID, MessageID: in.MessageID,
				Kind: "final", Text: newConversationConfirmation, State: "queued", ConversationID: c.ID}, now)
			if err != nil {
				return domain.Conversation{}, err
			}
		}
		return c, nil
	})
}

func acceptInboxRun(ctx context.Context, tx *sql.Tx, run domain.Run, now time.Time) error {
	origin := run.Origin
	_, err := tx.ExecContext(ctx, `UPDATE inbox SET run_id=?,closed_at=? WHERE tenant_id=? AND binding_id=? AND message_id=?`,
		run.ID, now, run.Tenant, origin.BindingID, origin.MessageID)
	if err != nil {
		return err
	}
	return putDelivery(ctx, tx, application.Delivery{Tenant: run.Tenant, BindingID: origin.BindingID, MessageID: origin.MessageID,
		Kind: "processing_reaction", State: "queued"}, now)
}

func queueRunDelivery(ctx context.Context, tx *sql.Tx, run domain.Run, now time.Time) error {
	target := (*domain.DeliveryTarget)(nil)
	if run.Schedule != nil {
		target = run.Schedule.Delivery
	}
	if run.Origin == nil && target == nil {
		return nil
	}
	d := application.Delivery{Tenant: run.Tenant, Kind: "final", State: "queued", ConversationID: run.ConversationID}
	authNotice := run.Schedule != nil && run.Schedule.Personal != nil && run.ErrorCode == "PERSONAL_SCHEDULE_AUTH_REQUIRED"
	if target != nil {
		if run.Status != "succeeded" && !(run.Status == "failed" && (target.NotifyOnFailure || authNotice)) {
			return nil
		}
		d.ID, d.Kind = scheduledDeliveryPrefix+run.ID, "scheduled"
		d.BindingID, d.MessageID, d.Target = target.BindingID, run.ID, target
	} else {
		d.BindingID, d.MessageID = run.Origin.BindingID, run.Origin.MessageID
	}
	switch run.Status {
	case "needs_attention":
		d.Kind, d.Text = "attention", "工具结果需要人工确认，当前会话已暂停。"
	case "succeeded":
		d.Text = "任务已完成。"
		if run.Result != nil && run.Result.Text != "" {
			d.Text = run.Result.Text
		}
		seen := make(map[string]struct{}, len(run.Files))
		for _, file := range run.Files {
			if file.Kind != "artifact" || file.ID == "" {
				continue
			}
			if _, exists := seen[file.ID]; exists {
				continue
			}
			seen[file.ID] = struct{}{}
			d.Artifacts = append(d.Artifacts, file)
		}
	case "failed":
		d.Text = "任务执行失败。"
		switch {
		case authNotice:
			d.Text = run.Error
		case run.ErrorCode == "RUN_DEADLINE_EXCEEDED":
			d.Text = "任务执行超时，已停止。"
			for _, tool := range run.Tools {
				if tool.State == "unknown" {
					d.Text += "工具结果无法确认，请先核对再重试。"
					break
				}
			}
		case run.ErrorCode == "TOOL_RESULT_UNKNOWN" && target != nil:
			d.Text = "定时任务执行失败。工具结果无法确认，请在后台查看运行记录。"
		case run.ErrorCode == "TOOL_RESULT_UNKNOWN":
			d.Text = "工具调用结果无法确认，任务已停止。请先核对结果再重试。"
		}
	case "canceled":
		d.Text = "任务已取消。"
	default:
		return nil
	}
	return putDelivery(ctx, tx, d, now)
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func putDelivery(ctx context.Context, q executor, d application.Delivery, now time.Time) error {
	if d.ID == "" {
		d.ID = newID("delivery")
	}
	if d.State == "" {
		d.State = "queued"
	}
	if d.Tenant == "" || d.BindingID == "" || d.MessageID == "" || d.Kind == "" || d.State != "queued" {
		return domain.ErrInvalid
	}
	var artifacts, target []byte
	if len(d.Artifacts) > 0 {
		var err error
		artifacts, err = json.Marshal(d.Artifacts)
		if err != nil {
			return err
		}
	}
	if d.Target != nil {
		var err error
		target, err = json.Marshal(d.Target)
		if err != nil {
			return err
		}
	}
	_, err := q.ExecContext(ctx, `INSERT INTO deliveries
		(id,tenant_id,binding_id,message_id,kind,content_text,state,next_attempt_at,created_at,conversation_id,artifacts,target)
		VALUES (?,?,?,?,?,?,?,?,?,NULLIF(?,''),?,?) ON DUPLICATE KEY UPDATE id=id`,
		d.ID, d.Tenant, d.BindingID, d.MessageID, d.Kind, d.Text, d.State, now, now, d.ConversationID, artifacts, target)
	return err
}

func (s *Store) PutDelivery(ctx context.Context, d application.Delivery) error {
	now, err := dbTime(ctx, s.db)
	if err != nil {
		return err
	}
	return putDelivery(ctx, s.db, d, now)
}

func scanDelivery(row scanner) (application.Delivery, error) {
	var d application.Delivery
	var artifacts, target []byte
	if err := row.Scan(&d.ID, &d.Tenant, &d.BindingID, &d.MessageID, &d.Text, &d.Kind, &d.State, &d.Attempts, &d.LastError,
		&d.ConversationID, &artifacts, &target); err != nil {
		return application.Delivery{}, mapMissing(err)
	}
	if len(target) != 0 {
		if err := json.Unmarshal(target, &d.Target); err != nil {
			return application.Delivery{}, err
		}
	}
	if len(artifacts) > 0 {
		if err := json.Unmarshal(artifacts, &d.Artifacts); err != nil {
			return application.Delivery{}, err
		}
	}
	return d, nil
}

const deliveryFields = `id,tenant_id,binding_id,message_id,content_text,kind,state,attempts,COALESCE(last_error,''),
	COALESCE(conversation_id,''),artifacts,target`

func (s *Store) Deliveries(ctx context.Context, limit int) ([]application.Delivery, error) {
	limit = pageSize(limit)
	interrupted, err := s.listDeliveries(ctx, `WHERE kind IN ('final','processing_reaction','scheduled') AND state='sending' AND next_attempt_at<=UTC_TIMESTAMP(6) ORDER BY next_attempt_at,id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	for _, d := range interrupted {
		err := s.CompleteDelivery(ctx, d.ID, d.Attempts, "unknown", "delivery attempt was interrupted before confirmation")
		if err != nil && !errors.Is(err, domain.ErrConflict) {
			return nil, err
		}
	}
	return s.listDeliveries(ctx, `WHERE kind IN ('final','processing_reaction','scheduled') AND state='queued' AND next_attempt_at<=UTC_TIMESTAMP(6) ORDER BY next_attempt_at,created_at,id LIMIT ?`, limit)
}

func (s *Store) listDeliveries(ctx context.Context, filter string, args ...any) ([]application.Delivery, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+deliveryFields+" FROM deliveries "+filter, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]application.Delivery, 0)
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

// BeginDelivery persists the send attempt before the external call. An
// interrupted attempt is quarantined when its confirmation deadline expires.
func (s *Store) BeginDelivery(ctx context.Context, id string) (int, error) {
	attempt, err := transaction(ctx, s.db, func(tx *sql.Tx) (int, error) {
		d, err := scanDelivery(tx.QueryRowContext(ctx, "SELECT "+deliveryFields+" FROM deliveries WHERE id=?", id))
		if err != nil {
			return 0, err
		}
		if d.Kind == "final" || d.Kind == "processing_reaction" {
			if err := lockReactionSource(ctx, tx, d); err != nil {
				return 0, err
			}
		}

		var available time.Time
		err = tx.QueryRowContext(ctx, `SELECT state,attempts,next_attempt_at FROM deliveries WHERE id=? FOR UPDATE`, id).
			Scan(&d.State, &d.Attempts, &available)
		if err != nil {
			return 0, mapMissing(err)
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return 0, err
		}
		if d.State != "queued" || available.After(now) {
			return 0, domain.ErrConflict
		}
		if !requiresSendAuthorization(d.Kind) {
			return 0, domain.ErrInvalid
		}
		skip := false
		if d.Kind == "processing_reaction" {
			final, err := reactionDeliveryState(ctx, tx, d, "final")
			if err != nil {
				return 0, err
			}
			skip = final != ""
		}
		if skip {
			_, err = tx.ExecContext(ctx, `UPDATE deliveries SET state='skipped' WHERE id=?`, id)
			return 0, err
		}
		if d.Kind == "final" {
			reaction, err := reactionDeliveryState(ctx, tx, d, "processing_reaction")
			if err != nil {
				return 0, err
			}
			if reaction == "sending" {
				return 0, domain.ErrConflict
			}
		}
		attempt := d.Attempts + 1
		stage := "sending"
		if requiresSendAuthorization(d.Kind) {
			stage = "preparing"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO delivery_attempts (tenant_id,delivery_id,attempt_no,state,error_text,created_at)
   VALUES (?,?,?,?,'',?)`, d.Tenant, id, attempt, stage, now); err != nil {
			return 0, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE deliveries SET state='sending',attempts=?,next_attempt_at=? WHERE id=?`, attempt, now.Add(90*time.Second), id)
		return attempt, err
	})
	if err == nil && attempt == 0 {
		return 0, domain.ErrConflict
	}
	return attempt, err
}

// CompleteDelivery applies a result only to the send attempt that is still current.
func (s *Store) CompleteDelivery(ctx context.Context, id string, attempt int, state, detail string) error {
	if attempt <= 0 {
		return domain.ErrInvalid
	}
	return s.finishDelivery(ctx, id, attempt, state, detail, "")
}

func (s *Store) FinishDelivery(ctx context.Context, id, state, detail string) error {
	return s.finishDelivery(ctx, id, 0, state, detail, "")
}

func (s *Store) finishDelivery(ctx context.Context, id string, attempt int, state, detail, reactionID string) error {
	if state != "sent" && state != "failed" && state != "unknown" && state != "retry" && state != "queued" && state != "skipped" {
		return domain.ErrInvalid
	}
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		d, err := scanDelivery(tx.QueryRowContext(ctx, "SELECT "+deliveryFields+" FROM deliveries WHERE id=? FOR UPDATE", id))
		if err != nil {
			return struct{}{}, err
		}
		if reactionID != "" && d.Kind != "processing_reaction" || d.Kind == "processing_reaction" && state == "sent" && reactionID == "" {
			return struct{}{}, domain.ErrInvalid
		}
		if attempt == 0 && d.State != "queued" {
			return struct{}{}, nil
		}
		if attempt > 0 && (d.State != "sending" || d.Attempts != attempt) {
			return struct{}{}, domain.ErrConflict
		}
		if requiresSendAuthorization(d.Kind) && attempt > 0 && (state == "unknown" || state == "sent") {
			var stage string
			err := tx.QueryRowContext(ctx, `SELECT state FROM delivery_attempts
				WHERE tenant_id=? AND delivery_id=? AND attempt_no=?`, d.Tenant, d.ID, attempt).Scan(&stage)
			if err != nil {
				return struct{}{}, mapMissing(err)
			}
			if stage == "preparing" {
				if state == "sent" {
					return struct{}{}, domain.ErrConflict
				}
				state = "retry"
				detail = "delivery was interrupted before the provider request was authorized"
			}
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return struct{}{}, err
		}
		if attempt == 0 {
			d.Attempts++
			_, err = tx.ExecContext(ctx, `INSERT INTO delivery_attempts (tenant_id,delivery_id,attempt_no,state,error_text,created_at)
   VALUES (?,?,?,?,?,?)`, d.Tenant, d.ID, d.Attempts, state, detail, now)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE delivery_attempts SET state=?,error_text=? WHERE tenant_id=? AND delivery_id=? AND attempt_no=?`,
				state, detail, d.Tenant, d.ID, attempt)
		}
		if err != nil {
			return struct{}{}, err
		}
		next := now
		target := state
		if state == "retry" || state == "queued" {
			target = "failed"
			if d.Attempts < 5 {
				target = "queued"
				next = now.Add(time.Second * time.Duration(1<<d.Attempts))
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE deliveries SET state=?,attempts=?,last_error=?,next_attempt_at=?,reaction_id=COALESCE(NULLIF(?,''),reaction_id) WHERE id=?`, target, d.Attempts, detail, next, reactionID, id)
		return struct{}{}, err
	})
	return err
}

func requiresSendAuthorization(kind string) bool {
	return kind == "final" || kind == "processing_reaction" || kind == "scheduled"
}

// DeliverySource retrieves the verified chat and provider metadata saved on ingest.
func (s *Store) DeliverySource(ctx context.Context, tenant, binding, messageID string) (chatID, payload string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT chat_id,raw_payload FROM inbox WHERE tenant_id=? AND binding_id=? AND message_id=?`,
		tenant, binding, messageID).Scan(&chatID, &payload)
	return chatID, payload, mapMissing(err)
}

// LookupDelivery returns a delivery regardless of its send state.
func (s *Store) LookupDelivery(ctx context.Context, tenant, id string) (application.Delivery, error) {
	return scanDelivery(s.db.QueryRowContext(ctx, "SELECT "+deliveryFields+" FROM deliveries WHERE tenant_id=? AND id=?", tenant, id))
}

// ListDeliveries includes terminal delivery records for project diagnostics.
func (s *Store) ListDeliveries(ctx context.Context, tenant string, limit int) ([]application.Delivery, error) {
	return s.listDeliveries(ctx, "WHERE tenant_id=? AND kind IN ('final','processing_reaction','scheduled') ORDER BY created_at DESC,id DESC LIMIT ?", tenant, pageSize(limit))
}

// RetryDelivery requeues a confirmed failure with its original delivery ID.
// A send with unknown outcome requires verification before it can be repeated.
func (s *Store) RetryDelivery(ctx context.Context, tenant, id string) error {
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		var state string
		err := tx.QueryRowContext(ctx, "SELECT state FROM deliveries WHERE tenant_id=? AND id=? FOR UPDATE", tenant, id).Scan(&state)
		if err != nil {
			return struct{}{}, mapMissing(err)
		}
		if state != "failed" {
			return struct{}{}, domain.ErrConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE deliveries SET state='queued',next_attempt_at=UTC_TIMESTAMP(6) WHERE tenant_id=? AND id=?`, tenant, id)
		return struct{}{}, err
	})
	return err
}
