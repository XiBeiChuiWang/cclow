package mysql

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const conversationFields = `id,tenant_id,application_id,subject_key,agent_id,external_context_key,
 created_at,last_event_seq,last_message_seq,head_run_id,queue_depth,last_run_seq,lease_owner,lease_epoch,lease_expires_at`

type conversationRow struct {
	domain.Conversation
	lastRunSeq int64
	leaseOwner sql.NullString
	epoch      int64
	expires    sql.NullTime
}

func scanConversation(row scanner) (conversationRow, error) {
	var c conversationRow
	var external, head sql.NullString
	err := row.Scan(&c.ID, &c.Tenant, &c.App, &c.Subject, &c.AgentID, &external, &c.CreatedAt, &c.EventSeq, &c.MessageSeq,
		&head, &c.QueueDepth, &c.lastRunSeq, &c.leaseOwner, &c.epoch, &c.expires)
	c.ExternalKey = external.String
	c.HeadRunID = head.String
	return c, mapMissing(err)
}

func readConversation(ctx context.Context, q queryer, tenant, id string, lock bool) (conversationRow, error) {
	query := "SELECT " + conversationFields + " FROM conversations WHERE tenant_id=? AND id=?"
	if lock {
		query += " FOR UPDATE"
	}
	return scanConversation(q.QueryRowContext(ctx, query, tenant, id))
}

const channelSubject = "channel"

func checkOwner(c conversationRow, p domain.Principal) error {
	if c.Tenant != p.Tenant || (p.App != "" && (p.App != c.App || (c.Subject != channelSubject && c.Subject != p.Subject()))) {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) GetConversation(ctx context.Context, p domain.Principal, id string) (domain.Conversation, error) {
	c, err := readConversation(ctx, s.db, p.Tenant, id, false)
	if err == nil {
		err = checkOwner(c, p)
	}
	if err != nil {
		return domain.Conversation{}, err
	}
	return c.Conversation, nil
}

func (s *Store) ListConversations(ctx context.Context, tenant string, limit int) ([]domain.Conversation, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+conversationFields+" FROM conversations WHERE tenant_id=? ORDER BY created_at DESC,id DESC LIMIT ?", tenant, pageSize(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Conversation, 0)
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, c.Conversation)
	}
	return result, rows.Err()
}

type idempotency struct {
	p                      domain.Principal
	operation, target, key string
	digest                 []byte
}

func (i idempotency) args() []any {
	return []any{i.p.Tenant, i.p.App, i.p.Subject(), i.operation, i.target, i.key}
}

func (i idempotency) reserve(ctx context.Context, tx *sql.Tx) (string, bool, error) {
	if i.key == "" {
		return "", false, nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO idempotency_keys
  (tenant_id,application_id,subject_key,operation,target_key,idempotency_key,request_digest,created_at)
  VALUES (?,?,?,?,?,?,?,UTC_TIMESTAMP(6))
  ON DUPLICATE KEY UPDATE idempotency_key=idempotency_key`, append(i.args(), i.digest)...)
	// Reserve the key before creating the resource. Existing reservations are
	// serialized by the unique index until their owning transaction commits.
	if err != nil {
		return "", false, err
	}
	return i.replay(ctx, tx)
}

func (i idempotency) replay(ctx context.Context, tx *sql.Tx) (string, bool, error) {
	var resource sql.NullString
	var digest []byte
	var created bool
	err := tx.QueryRowContext(ctx, `SELECT resource_id,request_digest,created FROM idempotency_keys
  WHERE tenant_id=? AND application_id=? AND subject_key=? AND operation=? AND target_key=? AND idempotency_key=? FOR UPDATE`, i.args()...).Scan(&resource, &digest, &created)
	if err != nil {
		return "", false, err
	}
	if !bytes.Equal(digest, i.digest) {
		return "", false, domain.ErrConflict
	}
	return resource.String, created, nil
}

func (i idempotency) record(ctx context.Context, tx *sql.Tx, resource string, created bool) error {
	if i.key == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE idempotency_keys SET resource_id=?,created=?
  WHERE tenant_id=? AND application_id=? AND subject_key=? AND operation=? AND target_key=? AND idempotency_key=?`, append([]any{resource, created}, i.args()...)...)
	return err
}

type createdConversation struct {
	conversation domain.Conversation
	created      bool
}

func (s *Store) CreateConversation(ctx context.Context, p domain.Principal, agent, external, key string) (domain.Conversation, bool, error) {
	if p.Tenant == "" || p.App == "" || agent == "" || len(external) > 256 || len(key) > 128 || len(p.Subject()) > 192 {
		return domain.Conversation{}, false, domain.ErrInvalid
	}
	digest, err := requestDigest([2]string{agent, external})
	if err != nil {
		return domain.Conversation{}, false, err
	}
	result, err := transaction(ctx, s.db, func(tx *sql.Tx) (createdConversation, error) {
		if err := ensureProjectNotRetired(ctx, tx, p.Tenant, true); err != nil {
			return createdConversation{}, err
		}
		idem := idempotency{p: p, operation: "conversation.create", target: "-", key: key, digest: digest}
		existing, priorCreated, err := idem.reserve(ctx, tx)
		if err != nil {
			return createdConversation{}, err
		}
		if existing != "" {
			c, err := readConversation(ctx, tx, p.Tenant, existing, false)
			return createdConversation{c.Conversation, priorCreated}, err
		}

		now, err := dbTime(ctx, tx)
		if err != nil {
			return createdConversation{}, err
		}
		c := domain.Conversation{ID: newID("conv"), Tenant: p.Tenant, App: p.App, Subject: p.Subject(), AgentID: agent, ExternalKey: external, CreatedAt: now}
		err = insertConversation(ctx, tx, c)
		created := true
		if duplicate(err) && external != "" {
			match, readErr := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationFields+` FROM conversations
    WHERE tenant_id=? AND application_id=? AND subject_key=? AND external_context_key=?`, p.Tenant, p.App, p.Subject(), external))
			if readErr != nil {
				return createdConversation{}, readErr
			}
			if match.AgentID != agent {
				return createdConversation{}, domain.ErrConflict
			}
			c = match.Conversation
			created = false
		} else if err != nil {
			return createdConversation{}, err
		}
		if created {
			if _, err := enabledAgent(ctx, tx, p.Tenant, agent); err != nil {
				return createdConversation{}, err
			}
		}
		if err := idem.record(ctx, tx, c.ID, created); err != nil {
			return createdConversation{}, err
		}
		return createdConversation{c, created}, nil
	})
	return result.conversation, result.created, err
}

func insertConversation(ctx context.Context, tx *sql.Tx, c domain.Conversation) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO conversations (tenant_id,id,application_id,subject_key,agent_id,external_context_key,created_at)
  VALUES (?,?,?,?,?,NULLIF(?,''),?)`, c.Tenant, c.ID, c.App, c.Subject, c.AgentID, c.ExternalKey, c.CreatedAt)
	return err
}

func writeConversation(ctx context.Context, tx *sql.Tx, c conversationRow) error {
	_, err := tx.ExecContext(ctx, `UPDATE conversations SET last_run_seq=?,last_message_seq=?,last_event_seq=?,
  head_run_id=NULLIF(?,''),queue_depth=?,lease_owner=?,lease_epoch=?,lease_expires_at=? WHERE tenant_id=? AND id=?`,
		c.lastRunSeq, c.MessageSeq, c.EventSeq, c.HeadRunID, c.QueueDepth, c.leaseOwner, c.epoch, c.expires, c.Tenant, c.ID)
	return err
}

func (c *conversationRow) releaseLease() {
	c.leaseOwner = sql.NullString{}
	c.expires = sql.NullTime{}
}

func (c *conversationRow) closeRun(ctx context.Context, tx *sql.Tx, r domain.Run) error {
	c.QueueDepth--
	if c.HeadRunID != r.ID {
		return nil
	}
	c.releaseLease()
	c.HeadRunID = ""
	var next string
	err := tx.QueryRowContext(ctx, `SELECT id FROM runs WHERE tenant_id=? AND conversation_id=? AND queue_seq>? AND status='queued'
  ORDER BY queue_seq LIMIT 1`, c.Tenant, c.ID, r.QueueSeq).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	c.HeadRunID = next
	return nil
}

func (c *conversationRow) owns(lease domain.Lease, now time.Time) bool {
	return lease.Owner != "" && c.HeadRunID == lease.RunID && c.leaseOwner.Valid && c.leaseOwner.String == lease.Owner &&
		c.epoch == lease.Epoch && c.expires.Valid && c.expires.Time.After(now)
}
