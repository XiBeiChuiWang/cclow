package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"time"
)

func deliveryBudget(v deliveryRecord) int {
	if v.Target.Webhook != nil && v.Target.Webhook.MaxAttempts > 0 {
		return v.Target.Webhook.MaxAttempts
	}
	return 6
}
func updateDeliveryOperation(ctx context.Context, tx *sql.Tx, v deliveryRecord) error {
	if v.OperationID == "" {
		return nil
	}
	var raw []byte
	if e := tx.QueryRowContext(ctx, "SELECT data FROM async_operations WHERE tenant_id=? AND id=? FOR UPDATE", v.TenantID, v.OperationID).Scan(&raw); e != nil {
		return e
	}
	var op core.Operation
	if e := json.Unmarshal(raw, &op); e != nil {
		return e
	}
	switch v.Status {
	case "sending":
		op.Status = "running"
		if op.StartedAt == nil {
			at := now()
			op.StartedAt = &at
		}
	case "delivered":
		op.Status = "succeeded"
		at := now()
		op.FinishedAt = &at
		op.Result = map[string]any{"delivery_id": v.ID, "event_id": v.EventID}
	case "failed", "blocked":
		op.Status = "failed"
		at := now()
		op.FinishedAt = &at
		op.Error = v.Error
	}
	_, e := tx.ExecContext(ctx, "UPDATE async_operations SET data=? WHERE tenant_id=? AND id=?", jsonData(op), op.TenantID, op.ID)
	return e
}
func (s *Store) ClaimDelivery(ctx context.Context, owner string, ttl time.Duration) (*core.DeliveryClaim, error) {
	if owner == "" || ttl < 10*time.Millisecond || ttl > 5*time.Minute {
		return nil, core.Invalid("INVALID_LEASE", "invalid delivery owner or lease duration")
	}
	var out *core.DeliveryClaim
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		at := now()
		var raw []byte
		var epoch int64
		err := tx.QueryRowContext(ctx, `SELECT d.data,d.epoch FROM deliveries d WHERE ((d.status='pending' AND d.next_attempt_at<=?) OR (d.status='sending' AND (d.lease_until IS NULL OR d.lease_until<=?))) AND NOT EXISTS (SELECT 1 FROM deliveries previous WHERE previous.tenant_id=d.tenant_id AND previous.conversation_id=d.conversation_id AND previous.order_id<d.order_id AND previous.status IN ('pending','sending')) ORDER BY d.order_id LIMIT 1 FOR UPDATE SKIP LOCKED`, at, at).Scan(&raw, &epoch)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var v deliveryRecord
		if err = json.Unmarshal(raw, &v); err != nil {
			return err
		}
		if v.Status == "sending" {
			_, err = tx.ExecContext(ctx, "UPDATE delivery_attempts SET data=JSON_SET(data,'$.status','interrupted','$.finished_at',?) WHERE tenant_id=? AND delivery_id=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.status'))='sending'", at.Format(time.RFC3339Nano), v.TenantID, v.ID)
			if err != nil {
				return err
			}
			v.Failures++
			if v.Failures >= deliveryBudget(v) {
				v.Status = "failed"
				v.FinishedAt = &at
				v.NextAttemptAt = nil
				v.Error = core.Conflict("DELIVERY_RETRY_EXHAUSTED", "delivery recovery budget exhausted")
				if err = saveDelivery(ctx, tx, v); err != nil {
					return err
				}
				if err = updateDeliveryOperation(ctx, tx, v); err != nil {
					return err
				}
				return s.deliveryEvent(ctx, tx, v)
			}
		}
		if v.Part < 0 || v.Part >= len(v.Parts) {
			return core.Conflict("INVALID_DELIVERY_STATE", "delivery part is out of bounds")
		}
		v.Status = "sending"
		v.Attempts++
		v.UpdatedAt = at
		v.NextAttemptAt = nil
		a := core.DeliveryAttempt{ID: core.NewID("delivery_attempt"), DeliveryID: v.ID, Part: v.Part, Number: v.Attempts, Status: "sending", CreatedAt: at}
		if _, err = tx.ExecContext(ctx, "INSERT INTO delivery_attempts (tenant_id,id,delivery_id,created_at,data) VALUES (?,?,?,?,?)", v.TenantID, a.ID, v.ID, at, jsonData(a)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE deliveries SET lease_owner=?,lease_until=?,epoch=? WHERE tenant_id=? AND id=?", owner, at.Add(ttl), epoch+1, v.TenantID, v.ID); err != nil {
			return err
		}
		if err = saveDelivery(ctx, tx, v); err != nil {
			return err
		}
		if err = updateDeliveryOperation(ctx, tx, v); err != nil {
			return err
		}
		out = &core.DeliveryClaim{Delivery: v.Delivery, Target: v.Target, Payload: v.Payload, Text: v.Parts[v.Part], Owner: owner, Epoch: epoch + 1, AttemptID: a.ID}
		return nil
	})
	return out, e
}
func (s *Store) CompleteDelivery(ctx context.Context, claim core.DeliveryClaim, outcome core.DeliveryOutcome) error {
	if outcome.Status != "delivered" && outcome.Status != "retry" && outcome.Status != "failed" && outcome.Status != "blocked" {
		return core.Invalid("INVALID_DELIVERY_OUTCOME", "invalid delivery outcome")
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		at := now()
		var raw []byte
		var owner string
		var epoch int64
		var until sql.NullTime
		err := tx.QueryRowContext(ctx, "SELECT data,COALESCE(lease_owner,''),epoch,lease_until FROM deliveries WHERE tenant_id=? AND id=? FOR UPDATE", claim.TenantID, claim.ID).Scan(&raw, &owner, &epoch, &until)
		if err != nil {
			return noRows(err)
		}
		var v deliveryRecord
		if err = json.Unmarshal(raw, &v); err != nil {
			return err
		}
		if v.Status != "sending" || owner != claim.Owner || epoch != claim.Epoch || !until.Valid || !until.Time.After(at) || v.Part != claim.Part {
			return core.ErrLeaseLost
		}
		var attemptRaw []byte
		if err = tx.QueryRowContext(ctx, "SELECT data FROM delivery_attempts WHERE tenant_id=? AND id=? AND delivery_id=? FOR UPDATE", v.TenantID, claim.AttemptID, v.ID).Scan(&attemptRaw); err != nil {
			return err
		}
		var attempt core.DeliveryAttempt
		if err = json.Unmarshal(attemptRaw, &attempt); err != nil {
			return err
		}
		if attempt.Status != "sending" || attempt.Part != v.Part {
			return core.ErrLeaseLost
		}
		attempt.Status = outcome.Status
		attempt.HTTPStatus = outcome.HTTPStatus
		attempt.RemoteID = shortSafe(outcome.RemoteID)
		attempt.Error = outcome.Error
		attempt.FinishedAt = &at
		if _, err = tx.ExecContext(ctx, "UPDATE delivery_attempts SET data=? WHERE tenant_id=? AND id=?", jsonData(attempt), v.TenantID, attempt.ID); err != nil {
			return err
		}
		v.UpdatedAt = at
		v.Error = outcome.Error
		v.NextAttemptAt = nil
		switch outcome.Status {
		case "delivered":
			v.Part++
			v.Failures = 0
			if attempt.RemoteID != "" {
				v.RemoteIDs = append(v.RemoteIDs, attempt.RemoteID)
			}
			if v.Part == len(v.Parts) {
				v.Status = "delivered"
				v.FinishedAt = &at
			} else {
				v.Status = "pending"
				next := at.Add(time.Second)
				v.NextAttemptAt = &next
			}
		case "retry":
			v.Failures++
			if v.Failures >= deliveryBudget(v) {
				v.Status = "failed"
				v.FinishedAt = &at
			} else {
				v.Status = "pending"
				delay := time.Duration(1<<min(v.Failures, 8)) * time.Second
				delay = max(delay, outcome.RetryAfter)
				delay = min(delay, 300*time.Second)
				next := at.Add(delay)
				v.NextAttemptAt = &next
			}
		case "failed":
			v.Status = "failed"
			v.FinishedAt = &at
		case "blocked":
			v.Status = "blocked"
		}
		if err = saveDelivery(ctx, tx, v); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE deliveries SET lease_owner=NULL,lease_until=NULL WHERE tenant_id=? AND id=?", v.TenantID, v.ID); err != nil {
			return err
		}
		if err = updateDeliveryOperation(ctx, tx, v); err != nil {
			return err
		}
		return s.deliveryEvent(ctx, tx, v)
	})
}
func (s *Store) Redeliver(ctx context.Context, p core.Principal, id, key string) (core.Operation, bool, error) {
	var op core.Operation
	replay := false
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "redeliver:"+id, key, digest(id))
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &op)
		}
		v, e := readDelivery(ctx, tx, p.TenantID, id)
		if e != nil {
			return e
		}
		if !p.Allows(v.AgentID, v.BindingID) {
			return core.NotFound()
		}
		if v.Status == "pending" || v.Status == "sending" {
			return core.Conflict("DELIVERY_ACTIVE", "delivery already has a pending sender")
		}
		at := now()
		op = core.Operation{ID: core.NewID("operation"), TenantID: p.TenantID, ConversationID: v.ConversationID, AgentID: v.AgentID, BindingID: v.BindingID, RunID: v.RunID, Kind: "redelivery", TargetRef: v.ID, Status: "queued", InitiatedBy: p, CreatedAt: at}
		if _, e = tx.ExecContext(ctx, "INSERT INTO async_operations (tenant_id,id,conversation_id,created_at,data) VALUES (?,?,?,?,?)", op.TenantID, op.ID, op.ConversationID, at, jsonData(op)); e != nil {
			return e
		}
		if v.Status == "delivered" {
			v.Part = 0
			v.RemoteIDs = nil
		}
		v.Status = "pending"
		v.Failures = 0
		v.FinishedAt = nil
		v.Error = nil
		v.NextAttemptAt = &at
		v.OperationID = op.ID
		v.UpdatedAt = at
		if e = saveDelivery(ctx, tx, v); e != nil {
			return e
		}
		if e = s.deliveryEvent(ctx, tx, v); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "redeliver:"+id, key, op)
	})
	return op, replay, err
}
