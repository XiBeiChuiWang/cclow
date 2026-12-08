package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func migrateProcessingReactions(ctx context.Context, conn *sql.Conn) error {
	return applyMigration(ctx, conn, 5, func() error {
		return addColumns(ctx, conn, "deliveries", "reaction_id", `ALTER TABLE deliveries
			ADD COLUMN reaction_id VARCHAR(256) NULL,
			ADD COLUMN reaction_cleared_at DATETIME(6) NULL`)
	})
}

// ProcessingReaction returns unresolved add evidence for a delivery's source.
func (s *Store) ProcessingReaction(ctx context.Context, d application.Delivery) (id, state string, err error) {
	var reactionID sql.NullString
	var cleared sql.NullTime
	err = s.db.QueryRowContext(ctx, `SELECT reaction_id,state,reaction_cleared_at FROM deliveries
		WHERE tenant_id=? AND binding_id=? AND message_id=? AND kind='processing_reaction'`,
		d.Tenant, d.BindingID, d.MessageID).Scan(&reactionID, &state, &cleared)
	if errors.Is(err, sql.ErrNoRows) || cleared.Valid {
		return "", "", nil
	}
	return reactionID.String, state, err
}

// CompleteProcessingReaction records the add outcome and provider identity
// together so a replacement worker can remove a successful reaction.
func (s *Store) CompleteProcessingReaction(ctx context.Context, id string, attempt int, state, detail, reactionID string) error {
	if attempt <= 0 || (state == "sent") != (reactionID != "") || len(reactionID) > 256 {
		return domain.ErrInvalid
	}
	return s.finishDelivery(ctx, id, attempt, state, detail, reactionID)
}

func (s *Store) RecordProcessingReaction(ctx context.Context, finalID string, attempt int, reactionID string) error {
	if reactionID == "" || len(reactionID) > 256 {
		return domain.ErrInvalid
	}
	return s.updateProcessingReaction(ctx, finalID, attempt, reactionID)
}

func (s *Store) ConfirmReactionRemoval(ctx context.Context, finalID string, attempt int) error {
	return s.updateProcessingReaction(ctx, finalID, attempt, "")
}

func (s *Store) updateProcessingReaction(ctx context.Context, finalID string, attempt int, reactionID string) error {
	if attempt <= 0 {
		return domain.ErrInvalid
	}
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		d, err := scanDelivery(tx.QueryRowContext(ctx, "SELECT "+deliveryFields+" FROM deliveries WHERE id=?", finalID))
		if err != nil {
			return struct{}{}, err
		}
		if d.Kind != "final" {
			return struct{}{}, domain.ErrConflict
		}
		if err := lockReactionSource(ctx, tx, d); err != nil {
			return struct{}{}, err
		}
		err = tx.QueryRowContext(ctx, `SELECT state,attempts FROM deliveries WHERE id=? FOR UPDATE`, finalID).Scan(&d.State, &d.Attempts)
		if err != nil {
			return struct{}{}, mapMissing(err)
		}
		if d.State != "sending" || d.Attempts != attempt {
			return struct{}{}, domain.ErrConflict
		}
		if reactionID == "" {
			_, err = tx.ExecContext(ctx, `UPDATE deliveries SET reaction_cleared_at=COALESCE(reaction_cleared_at,UTC_TIMESTAMP(6))
				WHERE tenant_id=? AND binding_id=? AND message_id=? AND kind='processing_reaction' AND state<>'sending'`,
				d.Tenant, d.BindingID, d.MessageID)
		} else {
			var existing sql.NullString
			err = tx.QueryRowContext(ctx, `SELECT reaction_id FROM deliveries
				WHERE tenant_id=? AND binding_id=? AND message_id=? AND kind='processing_reaction'
					AND state='unknown' AND reaction_cleared_at IS NULL FOR UPDATE`, d.Tenant, d.BindingID, d.MessageID).Scan(&existing)
			if err != nil {
				return struct{}{}, mapMissing(err)
			}
			if existing.Valid && existing.String != reactionID {
				return struct{}{}, domain.ErrConflict
			}
			_, err = tx.ExecContext(ctx, `UPDATE deliveries SET reaction_id=?
				WHERE tenant_id=? AND binding_id=? AND message_id=? AND kind='processing_reaction'`,
				reactionID, d.Tenant, d.BindingID, d.MessageID)
		}
		return struct{}{}, err
	})
	return err
}

// lockReactionSource serializes a final send claim with a reaction add claim.
// Run completion can queue a final delivery while the add is in flight.
func lockReactionSource(ctx context.Context, tx *sql.Tx, d application.Delivery) error {
	var seq int64
	err := tx.QueryRowContext(ctx, `SELECT seq FROM inbox WHERE tenant_id=? AND binding_id=? AND message_id=? FOR UPDATE`,
		d.Tenant, d.BindingID, d.MessageID).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func reactionDeliveryState(ctx context.Context, tx *sql.Tx, d application.Delivery, kind string) (string, error) {
	var state string
	err := tx.QueryRowContext(ctx, `SELECT state FROM deliveries
		WHERE tenant_id=? AND binding_id=? AND message_id=? AND kind=? FOR UPDATE`,
		d.Tenant, d.BindingID, d.MessageID, kind).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return state, err
}

// AuthorizeProcessingReaction records the permission to start the provider
// POST separately from claiming its delivery for local preflight.
func (s *Store) AuthorizeProcessingReaction(ctx context.Context, id string, attempt int) error {
	return s.authorizeFeishuPost(ctx, id, attempt, "processing_reaction")
}

// AuthorizeFinalReply permits the text POST only after any reaction has
// been removed or the database shows that an add could not have occurred.
func (s *Store) AuthorizeFinalReply(ctx context.Context, id string, attempt int) error {
	return s.authorizeFeishuPost(ctx, id, attempt, "final")
}

func (s *Store) AuthorizeScheduledDelivery(ctx context.Context, id string, attempt int) error {
	return s.authorizeFeishuPost(ctx, id, attempt, "scheduled")
}

func (s *Store) authorizeFeishuPost(ctx context.Context, id string, attempt int, kind string) error {
	if attempt <= 0 {
		return domain.ErrInvalid
	}
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		d, err := scanDelivery(tx.QueryRowContext(ctx, "SELECT "+deliveryFields+" FROM deliveries WHERE id=?", id))
		if err != nil {
			return struct{}{}, err
		}
		if d.Kind != kind {
			return struct{}{}, domain.ErrConflict
		}
		if kind == "scheduled" {
			if d.Target == nil || d.Target.BindingID != d.BindingID {
				return struct{}{}, domain.ErrConflict
			}
			if err := enabledScheduleProject(ctx, tx, d.Tenant); err != nil {
				return struct{}{}, err
			}
			identity, err := scheduleFeishuBinding(ctx, tx, d.Tenant, d.BindingID)
			if err != nil {
				return struct{}{}, err
			}
			if identity.AppID != d.Target.AppID {
				return struct{}{}, domain.ErrConflict
			}
		} else if err := lockReactionSource(ctx, tx, d); err != nil {
			return struct{}{}, err
		}
		var available time.Time
		err = tx.QueryRowContext(ctx, `SELECT state,attempts,next_attempt_at FROM deliveries WHERE id=? FOR UPDATE`, id).
			Scan(&d.State, &d.Attempts, &available)
		if err != nil {
			return struct{}{}, mapMissing(err)
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return struct{}{}, err
		}
		if d.State != "sending" || d.Attempts != attempt || !available.After(now) {
			return struct{}{}, domain.ErrConflict
		}
		if kind == "processing_reaction" {
			final, err := reactionDeliveryState(ctx, tx, d, "final")
			if err != nil {
				return struct{}{}, err
			}
			if final != "" {
				return struct{}{}, domain.ErrConflict
			}
		} else if kind == "final" {
			var absent bool
			err := tx.QueryRowContext(ctx, `SELECT reaction_cleared_at IS NOT NULL
				OR (reaction_id IS NULL AND state IN ('queued','failed','skipped')) FROM deliveries
				WHERE tenant_id=? AND binding_id=? AND message_id=? AND kind='processing_reaction' FOR UPDATE`,
				d.Tenant, d.BindingID, d.MessageID).Scan(&absent)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return struct{}{}, err
			}
			if err == nil && !absent {
				return struct{}{}, domain.ErrConflict
			}
		}
		result, err := tx.ExecContext(ctx, `UPDATE delivery_attempts SET state='posting'
			WHERE tenant_id=? AND delivery_id=? AND attempt_no=? AND state='preparing'`, d.Tenant, d.ID, attempt)
		if err != nil {
			return struct{}{}, err
		}
		changed, err := result.RowsAffected()
		if err == nil && changed != 1 {
			err = domain.ErrConflict
		}
		return struct{}{}, err
	})
	return err
}
