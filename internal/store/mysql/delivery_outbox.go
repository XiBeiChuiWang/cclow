package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"net/url"
	"strings"
	"unicode/utf8"
)

type deliveryRecord struct {
	core.Delivery
	Target      core.DeliveryTarget       `json:"_target"`
	Payload     json.RawMessage           `json:"_payload"`
	Parts       []string                  `json:"_parts"`
	OperationID string                    `json:"_operation_id,omitempty"`
	Feedback    *core.FeishuFeedbackState `json:"_feishu_feedback,omitempty"`
}

func splitReply(text string) []string {
	if text == "" {
		text = "任务已完成。"
	}
	parts := []string{}
	for len(text) > 10000 {
		n := 10000
		for !utf8.ValidString(text[:n]) {
			n--
		}
		parts = append(parts, text[:n])
		text = text[n:]
	}
	return append(parts, text)
}
func (s *Store) enqueueDelivery(ctx context.Context, tx *sql.Tx, c *convRecord, r runRecord, kind string) error {
	if r.value.Trigger == "compaction" {
		return nil
	}
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT data FROM run_delivery_targets WHERE tenant_id=? AND run_id=?", r.value.TenantID, r.value.ID).Scan(&raw)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var target core.DeliveryTarget
	if e = json.Unmarshal(raw, &target); e != nil {
		return e
	}
	text := ""
	if r.value.Status == "succeeded" {
		for _, id := range r.value.FinalMessageIDs {
			var data []byte
			if e = tx.QueryRowContext(ctx, "SELECT data FROM messages WHERE tenant_id=? AND id=? AND run_id=?", r.value.TenantID, id, r.value.ID).Scan(&data); e != nil {
				return e
			}
			var m core.Message
			if e = json.Unmarshal(data, &m); e != nil {
				return e
			}
			if text != "" {
				text += "\n"
			}
			text += (core.Input{Content: m.Content}).Text()
		}
	}
	if text == "" {
		text = "任务状态：" + r.value.Status
		if r.value.Error != nil {
			text += "（" + r.value.Error.Code + "）"
		}
	}
	at := now()
	v := deliveryRecord{Delivery: core.Delivery{ID: core.NewID("delivery"), TenantID: r.value.TenantID, ConversationID: r.value.ConversationID, RunID: r.value.ID, BindingID: r.value.BindingID, AgentID: r.value.AgentID, EventID: core.NewID("evt"), EventType: kind, TargetKind: target.Kind, Status: "pending", CreatedAt: at, UpdatedAt: at, NextAttemptAt: &at}, Target: target, Parts: []string{text}}
	if target.Kind == "webhook" {
		if target.Webhook == nil {
			return core.Invalid("INVALID_DELIVERY_TARGET", "missing Webhook endpoint")
		}
		v.EndpointID = target.Webhook.ID
		u, _ := url.Parse(target.Webhook.URL)
		v.TargetSummary = "webhook:" + u.Host
	} else if target.Kind == "feishu" {
		v.Parts = splitReply(text)
		v.TargetSummary = "feishu:" + target.Feishu.AppID
	} else {
		return core.Invalid("INVALID_DELIVERY_TARGET", "unknown channel")
	}
	v.PartCount = len(v.Parts)
	v.Payload = jsonData(map[string]any{"schema_version": 1, "event_id": v.EventID, "type": kind, "occurred_at": at, "tenant_id": v.TenantID, "conversation_id": v.ConversationID, "run_id": v.RunID, "data": map[string]any{"status": r.value.Status, "text": text, "final_message_ids": r.value.FinalMessageIDs, "artifact_ids": r.value.ArtifactIDs, "error": r.value.Error}})
	if _, e = tx.ExecContext(ctx, "INSERT INTO deliveries (tenant_id,id,conversation_id,status,next_attempt_at,created_at,data) VALUES (?,?,?,?,?,?,?)", v.TenantID, v.ID, v.ConversationID, v.Status, at, at, jsonData(v)); e != nil {
		return e
	}
	if e = s.appendEvent(ctx, tx, c, r.value.ID, "delivery.status_changed", map[string]any{"delivery_id": v.ID, "status": v.Status, "event_id": v.EventID}); e != nil {
		return e
	}
	return s.enqueueFeishuFeedback(ctx, tx, c, r.value, &target, core.FeishuFeedbackFinishedEvent)
}
func readDelivery(ctx context.Context, tx *sql.Tx, tenant, id string) (deliveryRecord, error) {
	var v deliveryRecord
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT data FROM deliveries WHERE tenant_id=? AND id=? FOR UPDATE", tenant, id).Scan(&raw)
	if e != nil {
		return v, noRows(e)
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
func saveDelivery(ctx context.Context, tx *sql.Tx, v deliveryRecord) error {
	_, e := tx.ExecContext(ctx, "UPDATE deliveries SET status=?,next_attempt_at=?,data=? WHERE tenant_id=? AND id=?", v.Status, v.NextAttemptAt, jsonData(v), v.TenantID, v.ID)
	return e
}
func (s *Store) deliveryEvent(ctx context.Context, tx *sql.Tx, v deliveryRecord) error {
	c, e := s.lockConversation(ctx, tx, v.TenantID, v.ConversationID)
	if e != nil {
		return e
	}
	return s.appendEvent(ctx, tx, &c, v.RunID, "delivery.status_changed", map[string]any{"delivery_id": v.ID, "status": v.Status, "next_part": v.Part, "attempts": v.Attempts})
}
func shortSafe(v string) string {
	v = strings.ToValidUTF8(v, "�")
	if len(v) > 256 {
		v = v[:256]
		for !utf8.ValidString(v) {
			v = v[:len(v)-1]
		}
	}
	return v
}
