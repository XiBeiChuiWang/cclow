package mysql

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
	"time"
)

//go:embed cli_auth_schema.sql
var cliAuthSchema string

func migrateCLIAuth(ctx context.Context, conn *sql.Conn) error {
	for _, statement := range strings.Split(cliAuthSchema, ";") {
		if strings.TrimSpace(statement) != "" {
			if _, e := conn.ExecContext(ctx, statement); e != nil {
				return e
			}
		}
	}
	return nil
}
func (s *Store) CreateCLIAuthProvider(ctx context.Context, tenant string, p core.CLIAuthProvider) error {
	_, e := s.db.ExecContext(ctx, "INSERT INTO cli_auth_providers(tenant_id,id,data) VALUES(?,?,?)", tenant, p.ID, jsonData(p))
	if e != nil {
		return core.Conflict("CLI_PROVIDER_EXISTS", "provider could not be created (ID may already exist)")
	}
	return nil
}
func (s *Store) GetCLIAuthProvider(ctx context.Context, tenant, id string) (p core.CLIAuthProvider, e error) {
	var raw []byte
	e = s.db.QueryRowContext(ctx, "SELECT data FROM cli_auth_providers WHERE tenant_id=? AND id=?", tenant, id).Scan(&raw)
	if e != nil {
		return p, noRows(e)
	}
	e = json.Unmarshal(raw, &p)
	return
}
func (s *Store) ListCLIAuthProviders(ctx context.Context, tenant string) ([]core.CLIAuthProvider, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM cli_auth_providers WHERE tenant_id=? ORDER BY id LIMIT 100", tenant)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.CLIAuthProvider{}
	for rows.Next() {
		var raw []byte
		var p core.CLIAuthProvider
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &p); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) CreateCLIConnection(ctx context.Context, c core.CLIConnection, cipher []byte) error {
	if c.Version > 1 {
		result, e := s.db.ExecContext(ctx, "UPDATE cli_auth_connections SET data=?,cipher=?,version=? WHERE tenant_id=? AND id=? AND version=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.status'))='revoked'", jsonData(c), cipher, c.Version, c.TenantID, c.ID, c.Version-1)
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		if e == nil && n != 1 {
			return core.Conflict("CLI_AUTH_CHANGED", "authorization changed during renewal")
		}
		return e
	}
	owner := c.Mode + ":" + c.UserID
	if c.Mode == "project" {
		owner += ":" + c.ID
	}
	_, e := s.db.ExecContext(ctx, "INSERT INTO cli_auth_connections(tenant_id,id,provider_id,owner_hash,user_id,mode,data,cipher,version) VALUES(?,?,?,?,?,?,?,?,?)", c.TenantID, c.ID, c.ProviderID, digest(owner), c.UserID, c.Mode, jsonData(c), cipher, c.Version)
	if e != nil {
		return core.Conflict("CLI_CONNECTION_EXISTS", "an authorization already exists for this user and provider")
	}
	return nil
}
func scanCLIConnection(row scanner) (c core.CLIConnection, cipher []byte, e error) {
	var raw []byte
	var version int64
	e = row.Scan(&raw, &cipher, &version)
	if e != nil {
		return c, nil, noRows(e)
	}
	e = json.Unmarshal(raw, &c)
	c.Version = version
	return
}
func (s *Store) GetCLIConnection(ctx context.Context, tenant, id string) (core.CLIConnection, []byte, error) {
	return scanCLIConnection(s.db.QueryRowContext(ctx, "SELECT data,cipher,version FROM cli_auth_connections WHERE tenant_id=? AND id=?", tenant, id))
}
func (s *Store) UserCLIConnection(ctx context.Context, tenant, provider, user string) (core.CLIConnection, []byte, error) {
	return scanCLIConnection(s.db.QueryRowContext(ctx, "SELECT data,cipher,version FROM cli_auth_connections WHERE tenant_id=? AND provider_id=? AND owner_hash=?", tenant, provider, digest("user:"+user)))
}
func (s *Store) ListCLIConnections(ctx context.Context, tenant, user string) ([]core.CLIConnection, error) {
	q := "SELECT data,cipher,version FROM cli_auth_connections WHERE tenant_id=?"
	args := []any{tenant}
	if user != "" {
		q += " AND mode='user' AND user_id=?"
		args = append(args, user)
	}
	q += " ORDER BY id LIMIT 100"
	rows, e := s.db.QueryContext(ctx, q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.CLIConnection{}
	for rows.Next() {
		c, _, e := scanCLIConnection(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// The row lock spans refresh and write, serializing rotating refresh tokens across hosts.
// Deliberately no automatic transaction retry: exchanging a refresh token is not replay-safe.
func (s *Store) UpdateCLIConnection(ctx context.Context, tenant, id string, fn func(*core.CLIConnection, []byte) ([]byte, error)) (c core.CLIConnection, e error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return c, e
	}
	defer tx.Rollback()
	c, cipher, e := scanCLIConnection(tx.QueryRowContext(ctx, "SELECT data,cipher,version FROM cli_auth_connections WHERE tenant_id=? AND id=? FOR UPDATE", tenant, id))
	if e != nil {
		return c, e
	}
	cipher, e = fn(&c, cipher)
	if e != nil {
		return c, e
	}
	c.UpdatedAt = now()
	_, e = tx.ExecContext(ctx, "UPDATE cli_auth_connections SET data=?,cipher=?,version=? WHERE tenant_id=? AND id=?", jsonData(c), cipher, c.Version, tenant, id)
	if e == nil {
		e = tx.Commit()
	}
	return c, e
}
func (s *Store) CreateCLIAuthSession(ctx context.Context, tenant, id, connection, token, state string, private []byte, expiry time.Time) error {
	_, e := s.db.ExecContext(ctx, "DELETE FROM cli_auth_sessions WHERE expires_at<UTC_TIMESTAMP(6)")
	if e != nil {
		return e
	}
	result, e := s.db.ExecContext(ctx, "INSERT INTO cli_auth_sessions(id,tenant_id,connection_id,token_hash,state_hash,private_data,expires_at) SELECT ?,?,?,?,?,?,? WHERE (SELECT COUNT(*) FROM cli_auth_sessions WHERE tenant_id=?)<1000", id, tenant, connection, digest(token), digest(state), private, expiry, tenant)
	if e != nil {
		return e
	}
	n, e := result.RowsAffected()
	if e == nil && n != 1 {
		return core.Conflict("CLI_AUTH_SESSION_LIMIT", "too many active authorization sessions; retry after expiry")
	}
	return e
}
func (s *Store) ConsumeCLIAuthSession(ctx context.Context, id, token string, callback bool) (tenant, connection string, private []byte, e error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return
	}
	defer tx.Rollback()
	where := "id=? AND token_hash=? AND started=FALSE"
	args := []any{id, digest(token)}
	if callback {
		where = "state_hash=? AND started=TRUE AND consumed=FALSE"
		args = []any{digest(token)}
	}
	e = tx.QueryRowContext(ctx, "SELECT id,tenant_id,connection_id,private_data FROM cli_auth_sessions WHERE "+where+" AND expires_at>UTC_TIMESTAMP(6) FOR UPDATE", args...).Scan(&id, &tenant, &connection, &private)
	if e != nil {
		e = core.Invalid("CLI_AUTH_SESSION_INVALID", "authorization session expired or already used")
		return
	}
	field := "started"
	if callback {
		field = "consumed"
	}
	_, e = tx.ExecContext(ctx, "UPDATE cli_auth_sessions SET "+field+"=TRUE WHERE id=?", id)
	if e == nil {
		e = tx.Commit()
	}
	return
}

// WithCLIProfileLock serializes profile mutations across workers without holding
// a connection row lock; revocation can commit while a login process is running.
func (s *Store) WithCLIProfileLock(ctx context.Context, tenant, id string, fn func() error) error {
	conn, e := s.db.Conn(ctx)
	if e != nil {
		return e
	}
	defer conn.Close()
	name := "cli_profile_" + fmt.Sprintf("%x", digest(tenant + "\x00" + id)[:20])
	var ok sql.NullInt64
	if e = conn.QueryRowContext(ctx, "SELECT GET_LOCK(?,0)", name).Scan(&ok); e != nil {
		return e
	}
	if !ok.Valid || ok.Int64 != 1 {
		return core.Conflict("CLI_AUTH_BUSY", "another authorization command is running")
	}
	defer conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK(?)", name)
	return fn()
}

// CLI auth idempotency stores only public metadata; the fingerprint is a digest
// of the request and credentials remain exclusively in the encrypted column.
func (s *Store) CreateCLIAuthProviderKey(ctx context.Context, p core.Principal, v core.CLIAuthProvider, key string) (out core.CLIAuthProvider, e error) {
	hash, e := fingerprint(v)
	if e != nil {
		return out, e
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "cli_auth_provider", key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			return json.Unmarshal(cached, &out)
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO cli_auth_providers(tenant_id,id,data) VALUES(?,?,?)", p.TenantID, v.ID, jsonData(v)); e != nil {
			return core.Conflict("CLI_PROVIDER_EXISTS", "provider already exists")
		}
		out = v
		return saveKey(ctx, tx, p, "cli_auth_provider", key, out)
	})
	return
}
func (s *Store) CreateCLIConnectionKey(ctx context.Context, p core.Principal, c core.CLIConnection, cipher []byte, key string, hash []byte) (out core.CLIConnection, e error) {
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "cli_auth_connection", key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			return json.Unmarshal(cached, &out)
		}
		if c.Version > 1 {
			result, e := tx.ExecContext(ctx, "UPDATE cli_auth_connections SET data=?,cipher=?,version=? WHERE tenant_id=? AND id=? AND version=? AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.status'))='revoked'", jsonData(c), cipher, c.Version, c.TenantID, c.ID, c.Version-1)
			if e != nil {
				return e
			}
			n, e := result.RowsAffected()
			if e != nil {
				return e
			}
			if n != 1 {
				return core.Conflict("CLI_AUTH_CHANGED", "authorization changed during renewal")
			}
			out = c
			return saveKey(ctx, tx, p, "cli_auth_connection", key, out)
		}
		owner := c.Mode + ":" + c.UserID
		if c.Mode == "project" {
			owner += ":" + c.ID
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO cli_auth_connections(tenant_id,id,provider_id,owner_hash,user_id,mode,data,cipher,version) VALUES(?,?,?,?,?,?,?,?,?)", c.TenantID, c.ID, c.ProviderID, digest(owner), c.UserID, c.Mode, jsonData(c), cipher, c.Version)
		if e != nil {
			return core.Conflict("CLI_CONNECTION_EXISTS", "an authorization already exists for this user and provider")
		}
		out = c
		return saveKey(ctx, tx, p, "cli_auth_connection", key, out)
	})
	return
}
func (s *Store) UpdateCLIConnectionKey(ctx context.Context, p core.Principal, id, key string, fn func(*core.CLIConnection, []byte) ([]byte, error)) (out core.CLIConnection, e error) {
	operation := "cli_auth_revoke:" + id
	hash := digest(operation)
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, operation, key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			return json.Unmarshal(cached, &out)
		}
		c, cipher, e := scanCLIConnection(tx.QueryRowContext(ctx, "SELECT data,cipher,version FROM cli_auth_connections WHERE tenant_id=? AND id=? FOR UPDATE", p.TenantID, id))
		if e != nil {
			return e
		}
		cipher, e = fn(&c, cipher)
		if e != nil {
			return e
		}
		c.UpdatedAt = now()
		_, e = tx.ExecContext(ctx, "UPDATE cli_auth_connections SET data=?,cipher=?,version=? WHERE tenant_id=? AND id=?", jsonData(c), cipher, c.Version, p.TenantID, id)
		if e != nil {
			return e
		}
		out = c
		return saveKey(ctx, tx, p, operation, key, out)
	})
	return
}
