package mysql

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func (s *Store) Authenticate(ctx context.Context, key string) (domain.Principal, error) {
	if key == "" {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	digest := sha256.Sum256([]byte(key))
	var p domain.Principal
	err := s.db.QueryRowContext(ctx, `SELECT credential.tenant_id,credential.application_id FROM app_credentials credential
  WHERE credential.token_digest=? AND credential.revoked_at IS NULL AND NOT EXISTS (
   SELECT 1 FROM resources rsrc JOIN resource_revisions rev USING (tenant_id,kind,id,version)
   WHERE rsrc.tenant_id='' AND rsrc.kind='tenant' AND rsrc.id=credential.tenant_id AND (rev.enabled=FALSE OR rsrc.retired_at IS NOT NULL)
  )`, digest[:]).Scan(&p.Tenant, &p.App)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	return p, err
}

func (s *Store) NewKey(ctx context.Context, tenant, app string) (string, error) {
	if tenant == "" || app == "" || strings.HasPrefix(app, "feishu:") || strings.HasPrefix(app, "debug:") {
		return "", domain.ErrInvalid
	}
	id := newID("key")
	var entropy [32]byte
	_, _ = rand.Read(entropy[:])
	token := id + "." + base64.RawURLEncoding.EncodeToString(entropy[:])
	digest := sha256.Sum256([]byte(token))
	return transaction(ctx, s.db, func(tx *sql.Tx) (string, error) {
		if err := ensureProjectNotRetired(ctx, tx, tenant, true); err != nil {
			return "", err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO app_credentials
			(tenant_id,id,application_id,token_digest,created_at) VALUES (?,?,?,?,UTC_TIMESTAMP(6))`, tenant, id, app, digest[:])
		return token, err
	})
}

func (s *Store) RevokeKey(ctx context.Context, tenant, id string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE app_credentials SET revoked_at=COALESCE(revoked_at, UTC_TIMESTAMP(6))
  WHERE tenant_id=? AND id=?`, tenant, id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 0 {
		return err
	}
	var found int
	return mapMissing(s.db.QueryRowContext(ctx, "SELECT 1 FROM app_credentials WHERE tenant_id=? AND id=?", tenant, id).Scan(&found))
}

func (s *Store) Keys(ctx context.Context, tenant string) ([]string, error) {
	keys, err := s.ListKeys(ctx, tenant)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(keys))
	for _, key := range keys {
		ids = append(ids, key.ID)
	}
	return ids, nil
}

// ListKeys exposes only the metadata required for active credential rotation.
func (s *Store) ListKeys(ctx context.Context, tenant string) ([]domain.AppKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT credential.id,credential.application_id,credential.created_at FROM app_credentials credential
		WHERE credential.tenant_id=? AND credential.revoked_at IS NULL AND NOT EXISTS (
			SELECT 1 FROM resources p WHERE p.tenant_id='' AND p.kind='tenant'
			AND p.id=credential.tenant_id AND p.retired_at IS NOT NULL
		) ORDER BY credential.created_at,credential.id`, tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.AppKey, 0)
	for rows.Next() {
		var key domain.AppKey
		if err := rows.Scan(&key.ID, &key.App, &key.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, key)
	}
	return result, rows.Err()
}

func scanResource(row scanner) (domain.Resource, error) {
	var r domain.Resource
	err := row.Scan(&r.Tenant, &r.Kind, &r.ID, &r.Version, &r.Name, &r.Enabled, &r.Data)
	return r, mapMissing(err)
}

func (s *Store) GetResource(ctx context.Context, tenant, kind, id string, version int64) (domain.Resource, error) {
	if version < 0 {
		return domain.Resource{}, domain.ErrInvalid
	}
	if version == 0 {
		if isFeishuCLIAccountID(tenant, kind, id) {
			bots, err := s.ListResources(ctx, tenant, "feishu")
			if err != nil {
				return domain.Resource{}, err
			}
			for _, bot := range bots {
				if feishuCLIAccountID(bot.ID) == id {
					if account, ok := feishuCLIAccount(bot); ok {
						return account, nil
					}
					break
				}
			}
		}
		return currentResource(ctx, s.db, tenant, kind, id)
	}
	return scanResource(s.db.QueryRowContext(ctx, `SELECT tenant_id,kind,id,version,name,enabled,data FROM resource_revisions
  WHERE tenant_id=? AND kind=? AND id=? AND version=?`, tenant, kind, id, version))
}

const currentResourceFields = `SELECT rev.tenant_id,rev.kind,rev.id,rev.version,rev.name,rev.enabled,rev.data
	FROM resources rsrc JOIN resource_revisions rev USING (tenant_id,kind,id,version)`

const currentProject = `NOT EXISTS (
	SELECT 1 FROM resources project WHERE project.tenant_id='' AND project.kind='tenant'
	AND project.id=rsrc.tenant_id AND project.retired_at IS NOT NULL
)`

func currentResource(ctx context.Context, q queryer, tenant, kind, id string) (domain.Resource, error) {
	return scanResource(q.QueryRowContext(ctx, currentResourceFields+`
		WHERE rsrc.tenant_id=? AND rsrc.kind=? AND rsrc.id=?
		AND rsrc.retired_at IS NULL AND `+currentProject, tenant, kind, id))
}

func enabledAgent(ctx context.Context, q queryer, tenant, id string) (domain.Resource, error) {
	agent, err := currentResource(ctx, q, tenant, "agent", id)
	if err == nil && !agent.Enabled {
		return domain.Resource{}, domain.ErrNotFound
	}
	return agent, err
}

func (s *Store) ListResources(ctx context.Context, tenant, kind string) ([]domain.Resource, error) {
	resources, err := readResources(ctx, s.db, currentResourceFields+`
		WHERE rsrc.tenant_id=? AND rsrc.kind=? AND rsrc.retired_at IS NULL AND `+currentProject+`
		ORDER BY rsrc.id`, tenant, kind)
	if err != nil || tenant == "" || kind != "account" {
		return resources, err
	}
	resources = slices.DeleteFunc(resources, func(resource domain.Resource) bool {
		var account domain.Account
		if json.Unmarshal(resource.Data, &account) != nil {
			return true
		}
		if account.Managed {
			return account.ProjectUserID == "" || account.UserIssuer == "" || account.Profile == ""
		}
		return account.Profile != ""
	})
	bots, err := s.ListResources(ctx, tenant, "feishu")
	if err != nil {
		return nil, err
	}
	for _, bot := range bots {
		if account, ok := feishuCLIAccount(bot); ok {
			resources = append(resources, account)
		}
	}
	return resources, nil
}

func readResources(ctx context.Context, q queryer, query string, args ...any) ([]domain.Resource, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Resource, 0)
	for rows.Next() {
		resource, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, resource)
	}
	return result, rows.Err()
}

func (s *Store) PutResource(ctx context.Context, resource domain.Resource, expected int64) (domain.Resource, error) {
	if isFeishuCLIAccountID(resource.Tenant, resource.Kind, resource.ID) {
		return domain.Resource{}, fmt.Errorf("%w: 飞书应用账号由机器人配置管理", domain.ErrConflict)
	}
	if resource.ID == "" || resource.Kind == "" || expected < 0 {
		return domain.Resource{}, domain.ErrInvalid
	}
	if len(resource.Data) == 0 {
		resource.Data = json.RawMessage(`{}`)
	}
	if !json.Valid(resource.Data) {
		return domain.Resource{}, domain.ErrInvalid
	}
	return transaction(ctx, s.db, func(tx *sql.Tx) (domain.Resource, error) {
		return putResource(ctx, tx, resource, expected)
	})
}

func putResource(ctx context.Context, tx *sql.Tx, resource domain.Resource, expected int64) (domain.Resource, error) {
	// Take the epoch lock before resource locks so a tool authorization
	// cannot record a permit against results from an older revision.
	if err := advanceConfiguration(ctx, tx); err != nil {
		return domain.Resource{}, err
	}
	if err := ensureProjectNotRetired(ctx, tx, resource.Tenant, false); err != nil {
		return domain.Resource{}, err
	}
	switch expected {
	case 0:
		_, err := tx.ExecContext(ctx, "INSERT INTO resources (tenant_id,kind,id,version) VALUES (?,?,?,1)", resource.Tenant, resource.Kind, resource.ID)
		if duplicate(err) {
			return domain.Resource{}, domain.ErrConflict
		}
		if err != nil {
			return domain.Resource{}, err
		}
	default:
		result, err := tx.ExecContext(ctx, `UPDATE resources SET version=version+1
    WHERE tenant_id=? AND kind=? AND id=? AND version=? AND retired_at IS NULL`, resource.Tenant, resource.Kind, resource.ID, expected)
		if err != nil {
			return domain.Resource{}, err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return domain.Resource{}, err
		}
		if changed == 0 {
			return domain.Resource{}, domain.ErrConflict
		}
	}
	resource.Version = expected + 1
	return resource, insertResourceRevision(ctx, tx, resource)
}

func insertResourceRevision(ctx context.Context, tx *sql.Tx, resource domain.Resource) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO resource_revisions (tenant_id,kind,id,version,name,enabled,data,created_at)
		VALUES (?,?,?,?,?,?,?,UTC_TIMESTAMP(6))`, resource.Tenant, resource.Kind, resource.ID, resource.Version, resource.Name, resource.Enabled, resource.Data)
	return err
}

func advanceConfiguration(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE configuration_epoch SET version=version+1 WHERE id=1`)
	return err
}

func (s *Store) Audit(ctx context.Context, actor, tenant, target, action string) error {
	return appendAudit(ctx, s.db, actor, tenant, target, action)
}

func appendAudit(ctx context.Context, q executor, actor, tenant, target, action string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO audit_log (tenant_id,actor,action,target,created_at)
  VALUES (?,?,?,?,UTC_TIMESTAMP(6))`, tenant, actor, action, target)
	return err
}
