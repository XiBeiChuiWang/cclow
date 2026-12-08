package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func (s *Store) RetireResource(ctx context.Context, tenant, kind, id string, expected int64, actor string) error {
	if kind == "" || id == "" || expected <= 0 || actor == "" || (kind == "tenant" && tenant != "") {
		return domain.ErrInvalid
	}
	if isFeishuCLIAccountID(tenant, kind, id) {
		return fmt.Errorf("%w: 飞书应用账号由机器人配置管理", domain.ErrConflict)
	}
	_, err := transaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		// Catalog writes take the epoch before inspecting references. Tool
		// grants holding a shared epoch must complete before retirement.
		if err := advanceConfiguration(ctx, tx); err != nil {
			return struct{}{}, err
		}
		target, err := currentResource(ctx, tx, tenant, kind, id)
		if err != nil {
			return struct{}{}, err
		}
		if target.Version != expected {
			return struct{}{}, fmt.Errorf("%w: %s %s is at version %d", domain.ErrConflict, kind, id, target.Version)
		}
		if err := checkResourceDependencies(ctx, tx, target); err != nil {
			return struct{}{}, err
		}
		if kind == "feishu" {
			if account, ok := feishuCLIAccount(target); ok {
				if err := checkResourceDependencies(ctx, tx, account); err != nil {
					return struct{}{}, err
				}
			}
		}
		result, err := tx.ExecContext(ctx, `UPDATE resources SET version=version+1,retired_at=UTC_TIMESTAMP(6)
			WHERE tenant_id=? AND kind=? AND id=? AND version=? AND retired_at IS NULL`, tenant, kind, id, expected)
		if err != nil {
			return struct{}{}, err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return struct{}{}, err
		}
		if rows == 0 {
			return struct{}{}, domain.ErrNotFound
		}
		if kind == "account" {
			if _, err := tx.ExecContext(ctx, "DELETE FROM cli_account_credentials WHERE tenant_id=? AND account_id=?", tenant, id); err != nil {
				return struct{}{}, err
			}
			if err := pauseRevokedAccountSchedules(ctx, tx, target); err != nil {
				return struct{}{}, err
			}
		}
		target.Enabled = false
		target.Version++
		if err := insertResourceRevision(ctx, tx, target); err != nil {
			return struct{}{}, err
		}
		auditTenant := tenant
		if kind == "tenant" {
			auditTenant = id
		}
		return struct{}{}, appendAudit(ctx, tx, actor, auditTenant, kind+":"+id, "retired")
	})
	return err
}

func projectRetired(ctx context.Context, q queryer, tenant string, lock bool) (bool, error) {
	if tenant == "" {
		return false, nil
	}
	var retired bool
	query := `SELECT retired_at IS NOT NULL FROM resources WHERE tenant_id='' AND kind='tenant' AND id=?`
	if lock {
		query += " FOR SHARE"
	}
	err := q.QueryRowContext(ctx, query, tenant).Scan(&retired)
	return retired, mapMissing(err)
}

func ensureProjectNotRetired(ctx context.Context, q queryer, tenant string, lock bool) error {
	retired, err := projectRetired(ctx, q, tenant, lock)
	if err == nil && retired {
		return domain.ErrNotFound
	}
	return err
}

var dependentKinds = map[string][]string{
	"agent":   {"feishu"},
	"model":   {"agent"},
	"skill":   {"agent", "cli"},
	"cli":     {"agent", "skill", "account"},
	"mcp":     {"agent", "skill"},
	"account": {"agent"},
	"secret":  {"model", "mcp", "account", "feishu"},
}

func checkResourceDependencies(ctx context.Context, tx *sql.Tx, target domain.Resource) error {
	kinds := dependentKinds[target.Kind]
	if len(kinds) == 0 {
		return nil
	}
	args := []any{target.Tenant, target.Tenant}
	placeholders := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		args = append(args, kind)
		placeholders = append(placeholders, "?")
	}
	resources, err := readResources(ctx, tx, currentResourceFields+`
		WHERE rev.enabled=TRUE AND rsrc.retired_at IS NULL
		AND (?='' OR rsrc.tenant_id=?) AND rsrc.kind IN (`+strings.Join(placeholders, ",")+`)
		AND `+currentProject+` ORDER BY rsrc.tenant_id,rsrc.kind,rsrc.id`, args...)
	if err != nil {
		return err
	}
	for _, resource := range resources {
		scope := resource.Tenant
		if scope == "" {
			scope = "platform"
		}
		source := scope + "/" + resource.Kind + "/" + resource.ID
		referenced, err := resourceReferences(resource, target)
		if err != nil {
			return fmt.Errorf("%w: cannot verify references from %s because its configuration is invalid", domain.ErrConflict, source)
		}
		if referenced {
			return fmt.Errorf("%w: %s %s is referenced by enabled %s", domain.ErrConflict, target.Kind, target.ID, source)
		}
	}
	return nil
}

func matchesReference(tenant string, ref domain.Ref, target domain.Resource) bool {
	if ref.Scope == "platform" {
		tenant = ""
	}
	return tenant == target.Tenant && ref.ID == target.ID
}

func resourceReferences(source, target domain.Resource) (bool, error) {
	switch source.Kind {
	case "agent":
		var agent domain.Agent
		if err := json.Unmarshal(source.Data, &agent); err != nil {
			return false, err
		}
		switch target.Kind {
		case "model":
			return matchesReference(source.Tenant, agent.Model, target) ||
				(agent.SummaryModel != nil && matchesReference(source.Tenant, *agent.SummaryModel, target)), nil
		case "skill":
			return matchesAnyReference(source.Tenant, agent.Skills, target), nil
		case "cli", "mcp":
			bindings := agent.CLI
			if target.Kind == "mcp" {
				bindings = agent.MCP
			}
			for _, binding := range bindings {
				if matchesReference(source.Tenant, binding.Ref, target) {
					return true, nil
				}
			}
		case "account":
			for _, binding := range agent.CLI {
				usesDefault := binding.Mode == "service" && binding.Account == target.ID
				if source.Tenant == target.Tenant && (usesDefault || binding.BackgroundAccount == target.ID) {
					return true, nil
				}
			}
		}
	case "cli":
		var cli domain.CLIConfig
		if err := json.Unmarshal(source.Data, &cli); err != nil {
			return false, err
		}
		return cli.Skill != nil && matchesReference(source.Tenant, *cli.Skill, target), nil
	case "skill":
		var skill domain.SkillConfig
		if err := json.Unmarshal(source.Data, &skill); err != nil {
			return false, err
		}
		refs := skill.RequiresCLI
		if target.Kind == "mcp" {
			refs = skill.RequiresMCP
		}
		return matchesAnyReference(source.Tenant, refs, target), nil
	case "model":
		var model domain.ModelConfig
		if err := json.Unmarshal(source.Data, &model); err != nil {
			return false, err
		}
		return source.Tenant == target.Tenant && model.Secret == target.ID, nil
	case "mcp":
		var server domain.MCPConfig
		if err := json.Unmarshal(source.Data, &server); err != nil {
			return false, err
		}
		return source.Tenant == target.Tenant && (server.Secret == target.ID || containsSecretRef(server.Env, target.ID)), nil
	case "account":
		var account domain.Account
		if err := json.Unmarshal(source.Data, &account); err != nil {
			return false, err
		}
		if target.Kind == "secret" {
			return source.Tenant == target.Tenant && containsSecretRef(account.SecretEnv, target.ID), nil
		}
		scope, id, ok := strings.Cut(account.Provider, ":")
		return ok && matchesReference(source.Tenant, domain.Ref{Scope: scope, ID: id}, target), nil
	case "feishu":
		var feishu struct {
			Agent  string `json:"agent_id"`
			Secret string `json:"secret_ref"`
		}
		if err := json.Unmarshal(source.Data, &feishu); err != nil {
			return false, err
		}
		ref := feishu.Agent
		if target.Kind == "secret" {
			ref = feishu.Secret
		}
		return source.Tenant == target.Tenant && ref == target.ID, nil
	}
	return false, nil
}

func matchesAnyReference(tenant string, refs []domain.Ref, target domain.Resource) bool {
	for _, ref := range refs {
		if matchesReference(tenant, ref, target) {
			return true
		}
	}
	return false
}

func containsSecretRef(refs map[string]string, id string) bool {
	for _, ref := range refs {
		if ref == id {
			return true
		}
	}
	return false
}
