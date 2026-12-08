package mysql

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

//go:embed schema.sql
var initialSchema string

//go:embed schedules.sql
var schedulesSchema string

//go:embed users.sql
var usersSchema string

type Store struct {
	db       *sql.DB
	database string
}

var _ application.Store = (*Store)(nil)

func Open(ctx context.Context, dsn string) (*Store, error) {
	config, err := mysqlDriver.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid MySQL DSN: %w", err)
	}
	config.ParseTime = true
	config.Loc = time.UTC
	connector, err := mysqlDriver.NewConnector(config)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	if err := migrate(ctx, db, config.DBName); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate MySQL: %w", err)
	}
	return &Store{db: db, database: config.DBName}, nil
}

func (s *Store) Close() error                          { return s.db.Close() }
func (s *Store) PingContext(ctx context.Context) error { return s.db.PingContext(ctx) }

func migrate(ctx context.Context, db *sql.DB, database string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	digest := sha256.Sum256([]byte(database))
	lockName := "agent-core:" + hex.EncodeToString(digest[:16])
	var locked sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 15)", lockName).Scan(&locked); err != nil {
		return err
	}
	if !locked.Valid || locked.Int64 != 1 {
		return errors.New("could not acquire migration lock")
	}
	// DDL implicitly commits. The connection-scoped lock protects migration
	// history even while a statement commits on the server.
	defer func() {
		release, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(release, "DO RELEASE_LOCK(?)", lockName); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
  version BIGINT UNSIGNED PRIMARY KEY, applied_at DATETIME(6) NOT NULL
 ) ENGINE=InnoDB`); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 1, func() error {
		for _, statement := range strings.Split(initialSchema, ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 2, func() error {
		return addColumns(ctx, conn, "resolutions", "result", `ALTER TABLE resolutions ADD COLUMN result MEDIUMTEXT NULL AFTER evidence`)
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 3, func() error {
		if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS configuration_epoch (
			id TINYINT UNSIGNED PRIMARY KEY CHECK (id = 1),
			version BIGINT UNSIGNED NOT NULL
		) ENGINE=InnoDB`); err != nil {
			return err
		}
		_, err := conn.ExecContext(ctx, `INSERT INTO configuration_epoch (id,version)
			VALUES (1,1) ON DUPLICATE KEY UPDATE id=id`)
		return err
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 4, func() error {
		return addColumns(ctx, conn, "inbox", "attempts", `ALTER TABLE inbox
			ADD COLUMN attempts INT UNSIGNED NOT NULL DEFAULT 0,
			ADD COLUMN next_attempt_at DATETIME(6) NULL,
			ADD COLUMN failed_at DATETIME(6) NULL,
			ADD COLUMN last_error MEDIUMTEXT NULL,
			ADD KEY inbox_due (closed_at,next_attempt_at,seq)`)
	}); err != nil {
		return err
	}
	if err := migrateProcessingReactions(ctx, conn); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 6, func() error {
		return addColumns(ctx, conn, "resources", "retired_at", `ALTER TABLE resources ADD COLUMN retired_at DATETIME(6) NULL`)
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 7, func() error {
		_, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS cli_account_credentials (
			tenant_id VARCHAR(64) NOT NULL,
			account_id VARCHAR(64) NOT NULL,
			profile_id VARCHAR(64) NOT NULL,
			ciphertext MEDIUMBLOB NOT NULL,
			updated_at DATETIME(6) NOT NULL,
			PRIMARY KEY (tenant_id, account_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin`)
		return err
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 8, func() error {
		return addColumns(ctx, conn, "deliveries", "artifacts", `ALTER TABLE deliveries
			ADD COLUMN conversation_id VARCHAR(64) NULL,
			ADD COLUMN artifacts JSON NULL`)
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 9, func() error {
		for _, statement := range strings.Split(schedulesSchema, ";") {
			if strings.TrimSpace(statement) != "" {
				if _, err := conn.ExecContext(ctx, statement); err != nil {
					return err
				}
			}
		}
		return addColumns(ctx, conn, "deliveries", "target", `ALTER TABLE deliveries ADD COLUMN target JSON NULL`)
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 10, func() error {
		for _, statement := range strings.Split(usersSchema, ";") {
			if strings.TrimSpace(statement) != "" {
				if _, err := conn.ExecContext(ctx, statement); err != nil {
					return err
				}
			}
		}
		return addColumns(ctx, conn, "schedules", "creator_user_id", `ALTER TABLE schedules
			ADD COLUMN creator_user_id VARCHAR(64) NULL,
			ADD COLUMN personal JSON NULL,
			ADD COLUMN pause_reason VARCHAR(64) NOT NULL DEFAULT '',
			ADD COLUMN personal_providers JSON NULL,
			ADD KEY schedules_by_user (tenant_id,creator_user_id,enabled)`)
	}); err != nil {
		return err
	}
	if err := applyMigration(ctx, conn, 11, func() error {
		return addColumns(ctx, conn, "schedules", "retired_at", `ALTER TABLE schedules ADD COLUMN retired_at DATETIME(6) NULL`)
	}); err != nil {
		return err
	}
	return applyMigration(ctx, conn, 12, func() error {
		return recoverNewConversationReplies(ctx, conn)
	})
}

// Only restore confirmations for the conversation currently mapped to a chat.
// Earlier resets may have been superseded while their replies were stuck.
func recoverNewConversationReplies(ctx context.Context, q executor) error {
	_, err := q.ExecContext(ctx, `UPDATE deliveries AS d
		JOIN inbox AS i ON i.tenant_id=d.tenant_id AND i.binding_id=d.binding_id AND i.message_id=d.message_id
		JOIN channel_contexts AS c ON c.tenant_id=i.tenant_id AND c.binding_id=i.binding_id
			AND c.chat_id=i.chat_id AND c.conversation_id=i.conversation_id
		LEFT JOIN deliveries AS reply ON reply.tenant_id=d.tenant_id AND reply.binding_id=d.binding_id
			AND reply.message_id=d.message_id AND reply.kind='final'
		SET d.kind='final', d.conversation_id=i.conversation_id, d.next_attempt_at=UTC_TIMESTAMP(6)
		WHERE d.kind='command' AND d.state='queued' AND d.attempts=0 AND d.content_text=?
			AND i.closed_at IS NOT NULL AND i.failed_at IS NULL AND i.run_id IS NULL AND reply.id IS NULL`,
		newConversationConfirmation)
	return err
}

func addColumns(ctx context.Context, conn *sql.Conn, table, column, ddl string) error {
	// A successful ALTER may have committed before recording the version.
	var exists int
	err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema=DATABASE() AND table_name=? AND column_name=?`, table, column).Scan(&exists)
	if err != nil || exists != 0 {
		return err
	}
	_, err = conn.ExecContext(ctx, ddl)
	return err
}

func applyMigration(ctx context.Context, conn *sql.Conn, version int, apply func() error) error {
	var applied int
	err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version=?`, version).Scan(&applied)
	if err != nil || applied != 0 {
		return err
	}
	if err := apply(); err != nil {
		return fmt.Errorf("schema version %d: %w", version, err)
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO schema_migrations (version,applied_at) VALUES (?,UTC_TIMESTAMP(6))`, version)
	return err
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type scanner interface{ Scan(...any) error }

type transactor interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}

func transaction[T any](ctx context.Context, db transactor, do func(*sql.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	value, err := do(tx)
	if err != nil {
		return zero, err
	}
	if err := tx.Commit(); err != nil {
		return zero, err
	}
	return value, nil
}

func dbTime(ctx context.Context, q queryer) (time.Time, error) {
	var now time.Time
	err := q.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&now)
	return now, err
}

func newID(prefix string) string {
	// crypto/rand.Read cannot fail on the supported Go version.
	var entropy [16]byte
	_, _ = rand.Read(entropy[:])
	return prefix + "_" + hex.EncodeToString(entropy[:])
}

func mapMissing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func duplicate(err error) bool {
	var server *mysqlDriver.MySQLError
	return errors.As(err, &server) && server.Number == 1062
}

func requestDigest(payload any) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	return digest[:], nil
}

func pageSize(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 1000 {
		return 1000
	}
	return limit
}
