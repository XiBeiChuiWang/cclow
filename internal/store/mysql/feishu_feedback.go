package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) enqueueFeishuFeedback(ctx context.Context, tx *sql.Tx, c *convRecord, r core.Run, target *core.DeliveryTarget, event string) error {
	if r.Trigger != "feishu" || target == nil || target.Kind != "feishu" || target.Feishu == nil || target.Reply == nil || target.Reply.MessageID == "" {
		return nil
	}
	// A resumed Run can stop more than once. One cleanup record is sufficient.
	id := "feedback_received_" + r.ID
	if event == core.FeishuFeedbackFinishedEvent {
		id = "feedback_finished_" + r.ID
	}
	at := now()
	v := deliveryRecord{Delivery: core.Delivery{ID: id, TenantID: r.TenantID, ConversationID: r.ConversationID, RunID: r.ID, BindingID: r.BindingID, AgentID: r.AgentID, TargetKind: "feishu", TargetSummary: "feishu:" + target.Feishu.AppID, EventID: core.NewID("evt"), EventType: event, Status: "pending", PartCount: 1, CreatedAt: at, UpdatedAt: at, NextAttemptAt: &at}, Target: *target, Parts: []string{"收到，正在处理…"}, Feedback: &core.FeishuFeedbackState{}}
	result, err := tx.ExecContext(ctx, "INSERT IGNORE INTO deliveries (tenant_id,id,conversation_id,status,next_attempt_at,created_at,data) VALUES (?,?,?,?,?,?,?)", r.TenantID, id, r.ConversationID, v.Status, at, at, jsonData(v))
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return nil
	}
	return s.appendEvent(ctx, tx, c, r.ID, "delivery.status_changed", map[string]any{"delivery_id": id, "status": v.Status, "event_id": v.EventID})
}

func (s *Store) claimFeishuFeedbackState(ctx context.Context, tx *sql.Tx, v *deliveryRecord) (*core.FeishuFeedbackState, error) {
	if !core.IsFeishuFeedback(v.EventType) {
		return nil, nil
	}
	state := core.FeishuFeedbackState{}
	if v.Feedback != nil {
		state = *v.Feedback
	}
	if v.EventType == core.FeishuReceivedEvent {
		// Persist uncertainty before external I/O, so a crash after POST can recover
		// the app-owned reaction when the Run stops.
		v.Feedback = &core.FeishuFeedbackState{ReactionID: state.ReactionID, Uncertain: true}
		return &state, nil
	}
	if v.Attempts > 0 && v.Feedback != nil {
		return &state, nil
	}
	var raw []byte
	err := tx.QueryRowContext(ctx, "SELECT data FROM deliveries WHERE tenant_id=? AND id=?", v.TenantID, "feedback_received_"+v.RunID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return &state, nil
	}
	if err != nil {
		return nil, err
	}
	var receipt deliveryRecord
	if err = json.Unmarshal(raw, &receipt); err != nil {
		return nil, err
	}
	if receipt.Feedback != nil {
		state = *receipt.Feedback
	}
	copy := state
	v.Feedback = &copy
	return &state, nil
}
