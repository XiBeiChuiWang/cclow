package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

// CLIProfileVersion snapshots the account row, including a retirement revision.
func (s *Store) CLIProfileVersion(ctx context.Context, tenant, account string) (int64, error) {
	if tenant == "" || account == "" {
		return 0, domain.ErrInvalid
	}
	var version int64
	err := s.db.QueryRowContext(ctx, `SELECT version FROM resources WHERE tenant_id=? AND kind='account' AND id=?`, tenant, account).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return version, err
}

// PublishCLIProfile commits the account binding and ciphertext together.
func (s *Store) PublishCLIProfile(ctx context.Context, resource domain.Resource, profile string, ciphertext []byte) error {
	var account domain.Account
	if resource.Tenant == "" || resource.ID == "" || resource.Kind != "account" ||
		resource.Version < 0 || !resource.Enabled || profile == "" || len(ciphertext) == 0 ||
		json.Unmarshal(resource.Data, &account) != nil || !account.Managed || account.Profile != profile ||
		account.Owner == "" || account.Provider == "" {
		return domain.ErrInvalid
	}
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		var previous domain.Account
		if resource.Version > 0 {
			var data []byte
			err := tx.QueryRowContext(ctx, `SELECT data FROM resource_revisions
				WHERE tenant_id=? AND kind='account' AND id=? AND version=?`,
				resource.Tenant, resource.ID, resource.Version).Scan(&data)
			if errors.Is(err, sql.ErrNoRows) {
				return struct{}{}, domain.ErrConflict
			}
			if err != nil {
				return struct{}{}, err
			}
			if json.Unmarshal(data, &previous) != nil || previous.Owner != account.Owner || previous.Provider != account.Provider {
				return struct{}{}, domain.ErrConflict
			}
		}
		if _, err := putResource(ctx, tx, resource, resource.Version); err != nil {
			if !previous.Managed || !errors.Is(err, domain.ErrConflict) {
				return struct{}{}, err
			}
			if err := restoreManagedCLIAccount(ctx, tx, resource); err != nil {
				return struct{}{}, err
			}
		}
		if account.ProjectUserID != "" {
			if err := activeProjectUser(ctx, tx, resource.Tenant, account.ProjectUserID); err != nil {
				return struct{}{}, err
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO cli_account_credentials
			(tenant_id,account_id,profile_id,ciphertext,updated_at) VALUES (?,?,?,?,UTC_TIMESTAMP(6))
			AS next ON DUPLICATE KEY UPDATE profile_id=next.profile_id,ciphertext=next.ciphertext,updated_at=next.updated_at`,
			resource.Tenant, resource.ID, profile, ciphertext)
		return struct{}{}, err
	})
	return err
}

// CLIProfileCiphertext reads one committed generation for account display.
func (s *Store) CLIProfileCiphertext(ctx context.Context, tenant, account, profile string) ([]byte, error) {
	var result []byte
	err := s.db.QueryRowContext(ctx, `SELECT ciphertext FROM cli_account_credentials
		WHERE tenant_id=? AND account_id=? AND profile_id=?`, tenant, account, profile).Scan(&result)
	return result, mapMissing(err)
}

func (s *Store) ListCLIAccountRevisions(ctx context.Context, tenant string) ([]domain.Resource, error) {
	return readResources(ctx, s.db, currentResourceFields+
		` WHERE rsrc.tenant_id=? AND rsrc.kind='account' AND `+currentProject+` ORDER BY rsrc.id`, tenant)
}

// Fresh authorization can restore only the exact tombstone it observed.
func restoreManagedCLIAccount(ctx context.Context, tx *sql.Tx, resource domain.Resource) error {
	result, err := tx.ExecContext(ctx, `UPDATE resources SET retired_at=NULL,version=version+1
		WHERE tenant_id=? AND kind='account' AND id=? AND version=? AND retired_at IS NOT NULL`,
		resource.Tenant, resource.ID, resource.Version)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return domain.ErrConflict
	}
	resource.Version++
	return insertResourceRevision(ctx, tx, resource)
}

type cliProfileLock struct {
	conn                           *sql.Conn
	name, tenant, account, profile string
	ciphertext                     []byte
}

func (s *Store) LockCLIProfile(ctx context.Context, tenant, account, profile string) (application.CLIProfileLock, error) {
	if tenant == "" || account == "" || profile == "" {
		return nil, domain.ErrInvalid
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(s.database + "\x00" + tenant + "\x00" + account))
	lock := &cliProfileLock{conn: conn, name: "cclow:cli:" + hex.EncodeToString(digest[:16]), tenant: tenant, account: account, profile: profile}
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 10)", lock.name).Scan(&acquired); err != nil {
		// A canceled query may have acquired the lock before the reply was lost.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		_ = conn.Close()
		return nil, err
	}
	if !acquired.Valid || acquired.Int64 != 1 {
		_ = conn.Close()
		return nil, errors.New("个人 CLI 凭证正由另一个任务使用，请稍后重试")
	}
	err = conn.QueryRowContext(ctx, `SELECT ciphertext FROM cli_account_credentials
		WHERE tenant_id=? AND account_id=? AND profile_id=?`, tenant, account, profile).Scan(&lock.ciphertext)
	if err != nil {
		_ = lock.Close()
		return nil, mapMissing(err)
	}
	return lock, nil
}

func (l *cliProfileLock) Ciphertext() []byte { return l.ciphertext }

func (l *cliProfileLock) Replace(ctx context.Context, ciphertext []byte) error {
	result, err := l.conn.ExecContext(ctx, `UPDATE cli_account_credentials SET ciphertext=?,updated_at=UTC_TIMESTAMP(6)
		WHERE tenant_id=? AND account_id=? AND profile_id=? AND IS_USED_LOCK(?)=CONNECTION_ID()`,
		ciphertext, l.tenant, l.account, l.profile, l.name)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrConflict
	}
	return nil
}

func (l *cliProfileLock) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := l.conn.ExecContext(ctx, "DO RELEASE_LOCK(?)", l.name)
	if err != nil {
		_ = l.conn.Raw(func(any) error { return driver.ErrBadConn })
	}
	return errors.Join(err, l.conn.Close())
}
