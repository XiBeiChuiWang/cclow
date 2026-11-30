// Package mysql implements transactional durable agent state in MySQL.
package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	driver "github.com/go-sql-driver/mysql"
)

//go:embed schema.sql
var schema string

type Store struct {
	db     *sql.DB
	limits atomic.Pointer[core.RuntimeLimits]
}

var _ core.Store = (*Store)(nil)

func Open(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid MySQL DSN configuration")
	}
	if cfg.DBName == "" {
		return nil, fmt.Errorf("MySQL database name is required")
	}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.MultiStatements = false
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(32)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect MySQL: %w", err)
	}
	return &Store{db: db}, nil
}
func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
func (s *Store) Migrate(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var name string
	if err = conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&name); err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(name))
	lock := fmt.Sprintf("cclow_migrate_%x", hash[:12])
	var ok sql.NullInt64
	if err = conn.QueryRowContext(ctx, "SELECT GET_LOCK(?,10)", lock).Scan(&ok); err != nil || !ok.Valid || ok.Int64 != 1 {
		return fmt.Errorf("could not acquire migration lock")
	}
	defer conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK(?)", lock)
	for _, statement := range strings.Split(schema, ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err = conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}
	}
	if err = migrateCLIAuth(ctx, conn); err != nil {
		return err
	}
	if err = migrateOwnership(ctx, conn); err != nil {
		return err
	}
	return migrateScheduleScopes(ctx, conn)
}
func (s *Store) transaction(ctx context.Context, fn func(*sql.Tx) error) error {
	for attempt := 0; attempt < 4; attempt++ {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return err
		}
		err = fn(tx)
		if err == nil {
			err = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
		if err == nil {
			return nil
		}
		var me *driver.MySQLError
		if (errors.Is(err, errConcurrentInsert) || errors.As(err, &me) && (me.Number == 1213 || me.Number == 1205)) && ctx.Err() == nil {
			continue
		}
		return err
	}
	return core.Conflict("DATABASE_BUSY", "transaction contention; retry the request")
}
func now() time.Time         { return time.Now().UTC().Truncate(time.Microsecond) }
func jsonData(v any) []byte  { b, _ := json.Marshal(v); return b }
func digest(v string) []byte { h := sha256.Sum256([]byte(v)); return h[:] }
func fingerprint(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, core.Invalid("INVALID_JSON", "invalid JSON value")
	}
	h := sha256.Sum256(b)
	return h[:], nil
}
func same(a, b []byte) bool { return string(a) == string(b) }
func noRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return core.NotFound()
	}
	return err
}

type scanner interface{ Scan(...any) error }
type convRecord struct {
	value core.Conversation
	seq   int64
}

func scanConv(row scanner) (convRecord, error) {
	var raw []byte
	var c convRecord
	err := row.Scan(&raw, &c.seq)
	if err != nil {
		return c, noRows(err)
	}
	err = json.Unmarshal(raw, &c.value)
	return c, err
}
func (s *Store) lockConversation(ctx context.Context, tx *sql.Tx, tenant, id string) (convRecord, error) {
	return scanConv(tx.QueryRowContext(ctx, "SELECT data,next_seq FROM conversations WHERE tenant_id=? AND id=? FOR UPDATE", tenant, id))
}
func (s *Store) saveConversation(ctx context.Context, tx *sql.Tx, c *convRecord) error {
	c.value.Seq = fmt.Sprint(c.seq)
	c.value.UpdatedAt = now()
	_, e := tx.ExecContext(ctx, "UPDATE conversations SET data=?,next_seq=?,status=?,blocked=?,updated_at=? WHERE tenant_id=? AND id=?", jsonData(c.value), c.seq, c.value.Status, c.value.Blocked, c.value.UpdatedAt, c.value.TenantID, c.value.ID)
	return e
}

type runRecord struct {
	value    core.Run
	config   core.AgentConfig
	admitted bool
}

func scanRun(row scanner) (runRecord, error) {
	var raw, cfg []byte
	var r runRecord
	if e := row.Scan(&raw, &cfg, &r.admitted); e != nil {
		return r, noRows(e)
	}
	var saved persistedRun
	if e := json.Unmarshal(raw, &saved); e != nil {
		return r, e
	}
	r.value = saved.Run
	r.value.ForceContextCompaction = saved.ForceContextCompaction
	e := json.Unmarshal(cfg, &r.config)
	return r, e
}
func readRun(ctx context.Context, tx *sql.Tx, tenant, id string) (runRecord, error) {
	return scanRun(tx.QueryRowContext(ctx, "SELECT data,config,admitted FROM runs WHERE tenant_id=? AND id=?", tenant, id))
}
func (s *Store) saveRun(ctx context.Context, tx *sql.Tx, r runRecord) error {
	_, e := tx.ExecContext(ctx, "UPDATE runs SET data=?,status=?,admitted=?,cancel_requested=?,attempt_count=? WHERE tenant_id=? AND id=?", jsonData(persistedRun{Run: r.value, ForceContextCompaction: r.value.ForceContextCompaction}), r.value.Status, r.admitted, r.value.CancelRequested, r.value.AttemptCount, r.value.TenantID, r.value.ID)
	return e
}
func (s *Store) appendEvent(ctx context.Context, tx *sql.Tx, c *convRecord, runID, kind string, payload any) error {
	c.seq++
	_, e := tx.ExecContext(ctx, "INSERT INTO session_events (tenant_id,conversation_id,seq,run_id,event_type,occurred_at,data) VALUES (?,?,?,?,?,?,?)", c.value.TenantID, c.value.ID, c.seq, runID, kind, now(), jsonData(payload))
	if e != nil {
		return e
	}
	return s.saveConversation(ctx, tx, c)
}
func (s *Store) checkLease(ctx context.Context, tx *sql.Tx, l core.Lease) (convRecord, runRecord, error) {
	var raw []byte
	var seq int64
	err := tx.QueryRowContext(ctx, "SELECT data,next_seq FROM conversations WHERE tenant_id=? AND id=? AND active_run_id=? AND lease_owner=? AND execution_epoch=? AND lease_until>UTC_TIMESTAMP(6) FOR UPDATE", l.TenantID, l.ConversationID, l.RunID, l.Owner, l.Epoch).Scan(&raw, &seq)
	if errors.Is(err, sql.ErrNoRows) {
		return convRecord{}, runRecord{}, core.ErrLeaseLost
	}
	if err != nil {
		return convRecord{}, runRecord{}, err
	}
	var c core.Conversation
	if err = json.Unmarshal(raw, &c); err != nil {
		return convRecord{}, runRecord{}, err
	}
	r, err := readRun(ctx, tx, l.TenantID, l.RunID)
	return convRecord{c, seq}, r, err
}
func (s *Store) reserveKey(ctx context.Context, tx *sql.Tx, p core.Principal, operation, key string, hash []byte) ([]byte, error) {
	if p.TenantID == "" {
		return nil, core.Invalid("INVALID_IDEMPOTENCY_KEY", "valid identity and idempotency key required")
	}
	return reserveScopedKey(ctx, tx, p, operation, key, hash)
}
func reserveScopedKey(ctx context.Context, tx *sql.Tx, p core.Principal, operation, key string, hash []byte) ([]byte, error) {
	if p.SubjectID == "" || p.SubjectType == "" || key == "" || len(key) > 256 {
		return nil, core.Invalid("INVALID_IDEMPOTENCY_KEY", "valid identity and idempotency key required")
	}
	subject := digest(p.SubjectKey())
	kh := digest(key)
	_, err := tx.ExecContext(ctx, "INSERT INTO request_keys (tenant_id,subject_hash,operation,request_hash,payload_hash,created_at) VALUES (?,?,?,?,?,?) ON DUPLICATE KEY UPDATE request_hash=request_hash", p.TenantID, subject, operation, kh, hash, now())
	if err != nil {
		return nil, err
	}
	var old, response []byte
	err = tx.QueryRowContext(ctx, "SELECT payload_hash,response FROM request_keys WHERE tenant_id=? AND subject_hash=? AND operation=? AND request_hash=? FOR UPDATE", p.TenantID, subject, operation, kh).Scan(&old, &response)
	if err != nil {
		return nil, err
	}
	if !same(old, hash) {
		return nil, core.Conflict("IDEMPOTENCY_CONFLICT", "same request key was used for different input")
	}
	return response, nil
}
func saveKey(ctx context.Context, tx *sql.Tx, p core.Principal, op, key string, v any) error {
	_, e := tx.ExecContext(ctx, "UPDATE request_keys SET response=? WHERE tenant_id=? AND subject_hash=? AND operation=? AND request_hash=?", jsonData(v), p.TenantID, digest(p.SubjectKey()), op, digest(key))
	return e
}

var errConcurrentInsert = errors.New("concurrent unique insert; retry fresh transaction")

func retryConcurrentInsert(err error) error {
	var me *driver.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return errConcurrentInsert
	}
	return err
}

type persistedRun struct {
	core.Run
	ForceContextCompaction bool `json:"_force_context_compaction,omitempty"`
}
