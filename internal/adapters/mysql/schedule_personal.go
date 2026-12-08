package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func scheduleTransaction[T any](ctx context.Context, db transactor, do func(*sql.Tx) (T, error)) (T, error) {
	return transaction(ctx, db, func(tx *sql.Tx) (T, error) {
		var version int64
		if err := tx.QueryRowContext(ctx, `SELECT version FROM configuration_epoch WHERE id=1 FOR SHARE`).Scan(&version); err != nil {
			var zero T
			return zero, err
		}
		return do(tx)
	})
}

func activeProjectUser(ctx context.Context, q queryer, tenant, userID string) error {
	var enabled bool
	err := q.QueryRowContext(ctx, `SELECT enabled FROM project_users WHERE tenant_id=? AND id=? FOR SHARE`, tenant, userID).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !enabled {
		return domain.ErrUserDisabled
	}
	return err
}

func personalIdentityEnabled(ctx context.Context, q queryer, tenant string, identity domain.PersonalScheduleIdentity) error {
	if err := activeProjectUser(ctx, q, tenant, identity.UserID); err != nil {
		return err
	}
	var userID string
	err := q.QueryRowContext(ctx, `SELECT user_id FROM project_user_identities
		WHERE tenant_id=? AND source='feishu' AND issuer=? AND subject=?`, tenant, identity.AppID, identity.OpenID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && userID != identity.UserID {
		return domain.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	bot, err := currentResource(ctx, q, tenant, "feishu", identity.BindingID)
	if errors.Is(err, domain.ErrNotFound) || err == nil && !bot.Enabled {
		return domain.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if !bindingAppMatches(bot, identity.AppID) {
		return domain.ErrUnauthorized
	}
	return nil
}

func (s *Store) CheckPersonalSchedule(ctx context.Context, tenant, id string, actor domain.PersonalScheduleIdentity) error {
	plan, err := scanSchedule(s.db.QueryRowContext(ctx, "SELECT "+scheduleFields+" FROM schedules WHERE tenant_id=? AND id=?", tenant, id))
	if err != nil {
		return err
	}
	if plan.Personal == nil || *plan.Personal != actor {
		return domain.ErrUnauthorized
	}
	if err := personalIdentityEnabled(ctx, s.db, tenant, actor); err != nil {
		return err
	}
	switch plan.PauseReason {
	case "authorization_required", "authorization_revoked":
		return application.ErrCLIAuthRequired
	case "user_disabled":
		return domain.ErrUserDisabled
	case "binding_unavailable":
		return domain.ErrUnauthorized
	default:
		return nil
	}
}

func (s *Store) TrackPersonalScheduleCLI(ctx context.Context, tenant, id, userID, provider string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE schedules SET personal_providers=
		JSON_ARRAY_APPEND(COALESCE(personal_providers,JSON_ARRAY()), '$', ?)
		WHERE tenant_id=? AND id=? AND creator_user_id=? AND personal IS NOT NULL
		AND NOT JSON_CONTAINS(COALESCE(personal_providers,JSON_ARRAY()),JSON_QUOTE(?))`,
		provider, tenant, id, userID, provider)
	return err
}

func (s *Store) BlockPersonalSchedule(ctx context.Context, tenant, id, userID, reason string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE schedules SET enabled=FALSE,next_fire_at=NULL,pause_reason=?,version=version+1,updated_at=UTC_TIMESTAMP(6)
		WHERE tenant_id=? AND id=? AND creator_user_id=? AND personal IS NOT NULL AND pause_reason=''`, reason, tenant, id, userID)
	return err
}

func pauseUserSchedules(ctx context.Context, tx *sql.Tx, tenant, userID, provider, reason string) error {
	if userID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE schedules SET enabled=FALSE,next_fire_at=NULL,pause_reason=?,version=version+1,updated_at=UTC_TIMESTAMP(6)
		WHERE tenant_id=? AND creator_user_id=? AND personal IS NOT NULL AND (enabled=TRUE OR pause_reason='')
		AND (?='' OR JSON_CONTAINS(COALESCE(personal_providers,JSON_ARRAY()),JSON_QUOTE(?)))`,
		reason, tenant, userID, provider, provider)
	return err
}

func pauseRevokedAccountSchedules(ctx context.Context, tx *sql.Tx, resource domain.Resource) error {
	var account domain.Account
	if json.Unmarshal(resource.Data, &account) != nil || !account.Managed || account.Provider == "" {
		return nil
	}
	return pauseUserSchedules(ctx, tx, resource.Tenant, account.ProjectUserID, account.Provider, "authorization_revoked")
}
