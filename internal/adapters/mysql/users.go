package mysql

import (
	"context"
	"database/sql"
	"errors"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const projectUserFields = `SELECT u.tenant_id,u.id,u.display_name,u.enabled,u.created_at,u.last_seen_at,
		i.source,i.issuer,i.subject,i.application
	FROM project_users u
	LEFT JOIN project_user_identities i ON i.tenant_id=u.tenant_id AND i.user_id=u.id`

const projectUserIdentityKey = `tenant_id=? AND source=? AND issuer=? AND subject=?`
const projectUserIdentityOwner = `SELECT user_id FROM project_user_identities WHERE ` + projectUserIdentityKey

func (s *Store) EnsureProjectUser(ctx context.Context, tenant string, identity domain.UserIdentity, displayName string) (domain.ProjectUser, error) {
	if tenant == "" || identity.Source == "" || identity.Issuer == "" || identity.Subject == "" {
		return domain.ProjectUser{}, domain.ErrInvalid
	}
	user, err := s.ensureProjectUser(ctx, tenant, identity, displayName)
	if duplicate(err) {
		// A concurrent registration won the identity key. The failed
		// transaction rolled back its user row, so reload the winner.
		return s.ensureProjectUser(ctx, tenant, identity, displayName)
	}
	return user, err
}

func (s *Store) ensureProjectUser(ctx context.Context, tenant string, identity domain.UserIdentity, displayName string) (domain.ProjectUser, error) {
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.ProjectUser, error) {
		if err := ensureProjectNotRetired(ctx, tx, tenant, true); err != nil {
			return domain.ProjectUser{}, err
		}
		var id string
		err := tx.QueryRowContext(ctx, projectUserIdentityOwner, tenant, identity.Source, identity.Issuer, identity.Subject).Scan(&id)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			id = newID("user")
			_, err := tx.ExecContext(ctx, `INSERT INTO project_users
				(tenant_id,id,display_name,enabled,created_at,last_seen_at)
				VALUES (?,?,?,TRUE,UTC_TIMESTAMP(6),UTC_TIMESTAMP(6))`, tenant, id, displayName)
			if err != nil {
				return domain.ProjectUser{}, err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO project_user_identities
				(tenant_id,source,issuer,subject,application,user_id) VALUES (?,?,?,?,?,?)`,
				tenant, identity.Source, identity.Issuer, identity.Subject, identity.Application, id)
			if err != nil {
				return domain.ProjectUser{}, err
			}
		case err != nil:
			return domain.ProjectUser{}, err
		default:
			if err := observeProjectUser(ctx, tx, tenant, id, identity, displayName); err != nil {
				return domain.ProjectUser{}, err
			}
		}
		return getProjectUser(ctx, tx, tenant, id)
	})
}

func observeProjectUser(ctx context.Context, tx *sql.Tx, tenant, id string, identity domain.UserIdentity, displayName string) error {
	enabled, err := lockProjectUser(ctx, tx, tenant, id)
	if err != nil || !enabled {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE project_users
		SET display_name=COALESCE(NULLIF(?,''),display_name),last_seen_at=GREATEST(last_seen_at,UTC_TIMESTAMP(6))
		WHERE tenant_id=? AND id=?`, displayName, tenant, id)
	if err != nil || identity.Application == "" {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE project_user_identities SET application=? WHERE `+projectUserIdentityKey,
		identity.Application, tenant, identity.Source, identity.Issuer, identity.Subject)
	return err
}

func (s *Store) FindProjectUser(ctx context.Context, tenant string, identity domain.UserIdentity) (domain.ProjectUser, error) {
	users, err := readProjectUsers(ctx, s.db, `WHERE u.tenant_id=? AND u.id=(`+projectUserIdentityOwner+`)`,
		tenant, tenant, identity.Source, identity.Issuer, identity.Subject)
	return oneProjectUser(users, err)
}

func (s *Store) GetProjectUser(ctx context.Context, tenant, id string) (domain.ProjectUser, error) {
	return getProjectUser(ctx, s.db, tenant, id)
}

func getProjectUser(ctx context.Context, q queryer, tenant, id string) (domain.ProjectUser, error) {
	users, err := readProjectUsers(ctx, q, `WHERE u.tenant_id=? AND u.id=?`, tenant, id)
	return oneProjectUser(users, err)
}

func oneProjectUser(users []domain.ProjectUser, err error) (domain.ProjectUser, error) {
	if err != nil {
		return domain.ProjectUser{}, err
	}
	if len(users) == 0 {
		return domain.ProjectUser{}, domain.ErrNotFound
	}
	return users[0], nil
}

func (s *Store) ListProjectUsers(ctx context.Context, tenant string) ([]domain.ProjectUser, error) {
	return readProjectUsers(ctx, s.db, `WHERE u.tenant_id=?`, tenant)
}

func readProjectUsers(ctx context.Context, q queryer, where string, args ...any) ([]domain.ProjectUser, error) {
	rows, err := q.QueryContext(ctx, projectUserFields+" "+where+`
		ORDER BY u.created_at,u.id,i.source,i.issuer,i.subject`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]domain.ProjectUser, 0)
	for rows.Next() {
		var user domain.ProjectUser
		var source, issuer, subject, application sql.NullString
		err := rows.Scan(&user.Tenant, &user.ID, &user.DisplayName, &user.Enabled, &user.CreatedAt, &user.LastSeenAt,
			&source, &issuer, &subject, &application)
		if err != nil {
			return nil, err
		}
		if len(users) == 0 || users[len(users)-1].ID != user.ID {
			user.Identities = make([]domain.UserIdentity, 0)
			users = append(users, user)
		}
		if source.Valid {
			current := &users[len(users)-1]
			current.Identities = append(current.Identities, domain.UserIdentity{
				Source: source.String, Issuer: issuer.String, Subject: subject.String, Application: application.String,
			})
		}
	}
	return users, rows.Err()
}

func lockProjectUser(ctx context.Context, tx *sql.Tx, tenant, id string) (bool, error) {
	var enabled bool
	err := tx.QueryRowContext(ctx, `SELECT enabled FROM project_users WHERE tenant_id=? AND id=? FOR UPDATE`,
		tenant, id).Scan(&enabled)
	return enabled, mapMissing(err)
}

func (s *Store) SetProjectUserEnabled(ctx context.Context, tenant, id string, enabled bool) (domain.ProjectUser, error) {
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.ProjectUser, error) {
		// Match the catalog's epoch-before-user-and-schedule lock order.
		var epoch int64
		if err := tx.QueryRowContext(ctx, `SELECT version FROM configuration_epoch WHERE id=1 FOR UPDATE`).Scan(&epoch); err != nil {
			return domain.ProjectUser{}, err
		}
		current, err := lockProjectUser(ctx, tx, tenant, id)
		if err != nil {
			return domain.ProjectUser{}, err
		}
		if current == enabled {
			return getProjectUser(ctx, tx, tenant, id)
		}
		if err := advanceConfiguration(ctx, tx); err != nil {
			return domain.ProjectUser{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE project_users SET enabled=? WHERE tenant_id=? AND id=?`, enabled, tenant, id); err != nil {
			return domain.ProjectUser{}, err
		}
		if !enabled {
			if err := pauseUserSchedules(ctx, tx, tenant, id, "", "user_disabled"); err != nil {
				return domain.ProjectUser{}, err
			}
		}
		return getProjectUser(ctx, tx, tenant, id)
	})
}
