package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (s *Store) CreateConversation(ctx context.Context, p core.Principal, cmd core.CreateConversation, key string) (core.Conversation, bool, error) {
	var result core.Conversation
	var replay bool
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		var err error
		result, replay, err = s.createConversationInTx(ctx, tx, p, cmd, key)
		return err
	})
	return result, replay, err
}
func (s *Store) createConversationInTx(ctx context.Context, tx *sql.Tx, p core.Principal, cmd core.CreateConversation, key string) (core.Conversation, bool, error) {
	var result core.Conversation
	replay := false
	if !p.AllowsAgent(cmd.AgentID) {
		return result, false, core.NotFound()
	}
	hash, e := fingerprint(cmd)
	if e != nil {
		return result, false, e
	}
	e = func() error {
		cached, err := s.reserveKey(ctx, tx, p, "create-conversation", key, hash)
		if err != nil {
			return err
		}
		if len(cached) > 0 {
			replay = true
			if err := json.Unmarshal(cached, &result); err != nil {
				return err
			}
			current, err := scanConv(tx.QueryRowContext(ctx, "SELECT data,next_seq FROM conversations WHERE tenant_id=? AND id=?", p.TenantID, result.ID))
			if err != nil {
				return err
			}
			if !core.CanAccessConversation(p, current.value) {
				return core.NotFound()
			}
			return nil
		}
		var external any
		if cmd.ExternalContextKey != "" {
			external = externalIdentity(p.Scope(), cmd.ExternalContextKey)
		}
		if external != nil {
			var unresolved int
			err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversations WHERE tenant_id=? AND binding_id=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.external_context_key'))=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.access.owner'))=CONCAT('unresolved:',id)", p.TenantID, cmd.BindingID, cmd.ExternalContextKey).Scan(&unresolved)
			if err != nil {
				return err
			}
			if unresolved > 0 {
				return core.Conflict("CONTEXT_MIGRATION_REQUIRED", "historical context requires administrator ownership review")
			}
			var raw []byte
			err = tx.QueryRowContext(ctx, "SELECT data FROM conversations WHERE tenant_id=? AND binding_id=? AND external_hash=? FOR UPDATE", p.TenantID, cmd.BindingID, external).Scan(&raw)
			if err == nil {
				if err = json.Unmarshal(raw, &result); err != nil {
					return err
				}
				if !core.CanAccessConversation(p, result) {
					return core.NotFound()
				}
				if result.AgentID != cmd.AgentID {
					return core.Conflict("CONVERSATION_BINDING_CONFLICT", "external context already uses another agent")
				}
				replay = true
				return saveKey(ctx, tx, p, "create-conversation", key, result)
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		at := now()
		result = core.Conversation{Access: p.Scope(), Purpose: p.Scope().Purpose, ID: core.NewID("conv"), TenantID: p.TenantID, BindingID: cmd.BindingID, AgentID: cmd.AgentID, ExternalContextKey: cmd.ExternalContextKey, Title: cmd.Title, Metadata: cmd.Metadata, Status: "active", Seq: "0", CreatedBy: p, CreatedAt: at, UpdatedAt: at}
		_, err = tx.ExecContext(ctx, "INSERT INTO conversations (tenant_id,id,binding_id,external_hash,status,created_at,updated_at,data) VALUES (?,?,?,?,?,?,?,?)", p.TenantID, result.ID, cmd.BindingID, external, "active", at, at, jsonData(result))
		if err != nil {
			return retryConcurrentInsert(err)
		}
		return saveKey(ctx, tx, p, "create-conversation", key, result)
	}()
	return result, replay, e
}
func (s *Store) SubmitRun(ctx context.Context, p core.Principal, conversationID string, cmd core.CreateRun, key string, cfg core.AgentConfig) (core.Run, bool, error) {
	var result core.Run
	var replay bool
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		var err error
		result, replay, err = s.submitRunInTx(ctx, tx, p, conversationID, cmd, key, cfg)
		return err
	})
	return result, replay, err
}
func (s *Store) submitRunInTx(ctx context.Context, tx *sql.Tx, p core.Principal, conversationID string, cmd core.CreateRun, key string, cfg core.AgentConfig) (core.Run, bool, error) {
	var result core.Run
	replay := false
	if cmd.SourceRequestID == "" || cfg.TenantID != p.TenantID || !p.AllowsAgent(cfg.AgentID) {
		return result, false, core.Invalid("INVALID_INPUT", "source request id and matching tenant configuration required")
	}
	hash, e := fingerprint(struct {
		ConversationID string
		Input          core.CreateRun
		Reply          *core.FeishuReply
		Trigger        string
	}{conversationID, cmd, cmd.Reply, cmd.TriggerType})
	if e != nil {
		return result, false, e
	}
	op := "submit-run:" + conversationID
	e = func() error {
		c, err := s.lockConversation(ctx, tx, p.TenantID, conversationID)
		if err != nil {
			return err
		}
		if c.value.AgentID != cfg.AgentID || c.value.BindingID != cfg.BindingID || !core.CanAccessConversation(p, c.value) {
			return core.NotFound()
		}
		cached, err := s.reserveKey(ctx, tx, p, op, key, hash)
		if err != nil {
			return err
		}
		if len(cached) > 0 {
			replay = true
			if err = json.Unmarshal(cached, &result); err != nil {
				return err
			}
			return ensureProtocolEvent(ctx, tx, p.TenantID, cfg.BindingID, cmd.ProtocolEventID, hash, result.ID)
		}

		if c.value.Status != "active" {
			return core.Conflict("CONVERSATION_ARCHIVED", "conversation does not accept new input")
		}
		var sourceHash []byte
		var runID string
		err = tx.QueryRowContext(ctx, "SELECT payload_hash,run_id FROM inbound_requests WHERE tenant_id=? AND binding_id=? AND source_hash=? FOR UPDATE", p.TenantID, c.value.BindingID, digest(cmd.SourceRequestID)).Scan(&sourceHash, &runID)
		if err == nil {
			if !same(sourceHash, hash) {
				return core.Conflict("SOURCE_REQUEST_CONFLICT", "source request id was reused for different input")
			}
			r, er := readRun(ctx, tx, p.TenantID, runID)
			if er != nil {
				return er
			}
			result = r.value
			replay = true
			if err = ensureProtocolEvent(ctx, tx, p.TenantID, cfg.BindingID, cmd.ProtocolEventID, hash, result.ID); err != nil {
				return err
			}
			return saveKey(ctx, tx, p, op, key, result)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err = s.admitRun(ctx, tx, p.TenantID, cfg.BindingID); err != nil {
			return err
		}
		target, err := cfg.ResolveDelivery(cmd.DeliveryEndpointID, cmd.Reply)
		if err != nil {
			return err
		}
		trigger := cmd.TriggerType
		if trigger == "" {
			trigger = "api"
		}
		result = core.Run{CredentialContext: cmd.CredentialContext, Metadata: cmd.Metadata, ID: core.NewID("run"), TenantID: p.TenantID, ConversationID: conversationID, BindingID: cfg.BindingID, AgentID: cfg.AgentID, Status: "queued", Trigger: trigger, SourceRequestID: cmd.SourceRequestID, ConfigRevision: cfg.Version, InitiatedBy: p, Input: cmd.Input, CreatedAt: now(), FinalMessageIDs: []string{}, ArtifactIDs: []string{}}
		if err = attachInputFiles(ctx, tx, p, conversationID, result.ID, cmd, &cfg); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO runs (tenant_id,id,conversation_id,status,created_at,data,config) VALUES (?,?,?,?,?,?,?)", p.TenantID, result.ID, conversationID, "queued", result.CreatedAt, jsonData(result), jsonData(cfg))
		if err != nil {
			return err
		}
		if target != nil {
			if _, err = tx.ExecContext(ctx, "INSERT INTO run_delivery_targets (tenant_id,run_id,data) VALUES (?,?,?)", p.TenantID, result.ID, jsonData(target)); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO inbound_requests (tenant_id,binding_id,source_hash,payload_hash,run_id) VALUES (?,?,?,?,?)", p.TenantID, c.value.BindingID, digest(cmd.SourceRequestID), hash, result.ID)
		if err != nil {
			return retryConcurrentInsert(err)
		}
		if err = s.appendEvent(ctx, tx, &c, result.ID, "run.queued", map[string]any{"run_id": result.ID, "status": "queued"}); err != nil {
			return err
		}
		if err = ensureProtocolEvent(ctx, tx, p.TenantID, cfg.BindingID, cmd.ProtocolEventID, hash, result.ID); err != nil {
			return err
		}
		if err = s.enqueueFeishuFeedback(ctx, tx, &c, result, target, core.FeishuReceivedEvent); err != nil {
			return err
		}
		return saveKey(ctx, tx, p, op, key, result)
	}()
	return result, replay, e
}
func (s *Store) RequestCancel(ctx context.Context, p core.Principal, id, key string) (core.Run, bool, error) {
	var result core.Run
	replayed := false
	op := "cancel-run:" + id
	hash := digest(id)
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		existing, err := readRun(ctx, tx, p.TenantID, id)
		if err != nil {
			return err
		}
		conv, err := s.lockConversation(ctx, tx, p.TenantID, existing.value.ConversationID)
		if err != nil {
			return err
		}
		if !core.CanAccessConversation(p, conv.value) {
			return core.NotFound()
		}
		cached, err := s.reserveKey(ctx, tx, p, op, key, hash)
		if err != nil {
			return err
		}
		if len(cached) > 0 {
			replayed = true
			return json.Unmarshal(cached, &result)
		}
		result, err = s.requestCancelInTx(ctx, tx, p, id)
		if err != nil {
			return err
		}
		return saveKey(ctx, tx, p, op, key, result)
	})
	return result, replayed, e
}

// Protocol receipt identity is separate from semantic message identity. Both are
// committed with the Run, including a new envelope for an existing message.
func ensureProtocolEvent(ctx context.Context, tx *sql.Tx, tenant, binding, event string, hash []byte, run string) error {
	if event == "" {
		return nil
	}
	var previous []byte
	var runID string
	err := tx.QueryRowContext(ctx, "SELECT payload_hash,run_id FROM protocol_event_receipts WHERE tenant_id=? AND binding_id=? AND event_hash=? FOR UPDATE", tenant, binding, digest(event)).Scan(&previous, &runID)
	if err == nil {
		if !same(previous, hash) || runID != run {
			return core.Conflict("PROTOCOL_EVENT_CONFLICT", "protocol event id was reused for different input")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO protocol_event_receipts (tenant_id,binding_id,event_hash,payload_hash,run_id) VALUES (?,?,?,?,?)", tenant, binding, digest(event), hash, run)
	return retryConcurrentInsert(err)
}

func (s *Store) requestCancelInTx(ctx context.Context, tx *sql.Tx, p core.Principal, id string) (core.Run, error) {
	r, err := readRun(ctx, tx, p.TenantID, id)
	if err != nil {
		return core.Run{}, err
	}
	if !p.AllowsAgent(r.value.AgentID) {
		return core.Run{}, core.NotFound()
	}
	c, err := s.lockConversation(ctx, tx, p.TenantID, r.value.ConversationID)
	if err != nil {
		return core.Run{}, err
	}
	if !core.CanAccessConversation(p, c.value) {
		return core.Run{}, core.NotFound()
	}
	r, err = readRun(ctx, tx, p.TenantID, id)
	if err != nil {
		return core.Run{}, err
	}
	if !r.value.Terminal() {
		r.value.CancelRequested = true
		kind := "run.status_changed"
		if r.value.Status == "queued" && !r.admitted && r.value.StartedAt == nil {
			r.value.Status = "canceled"
			at := now()
			r.value.FinishedAt = &at
			kind = "run.canceled"
		} else if r.value.Status != "needs_attention" {
			r.value.Status = "canceling"
		}
		if err = s.saveRun(ctx, tx, r); err != nil {
			return core.Run{}, err
		}
		if err = s.appendEvent(ctx, tx, &c, id, kind, map[string]any{"run_id": id, "status": r.value.Status, "cancel_requested": r.value.CancelRequested, "initiated_by": p}); err != nil {
			return core.Run{}, err
		}
		if r.value.Status == "canceled" {
			if err = s.enqueueDelivery(ctx, tx, &c, r, kind); err != nil {
				return core.Run{}, err
			}
		}
	}
	return r.value, nil
}
