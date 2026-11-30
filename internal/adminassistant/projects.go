package adminassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type projectQuery struct {
	ProjectID string `json:"project_id"`
}

type projectCreate struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type agentUpdate struct {
	ProjectID        string   `json:"project_id"`
	AgentID          string   `json:"agent_id"`
	Create           bool     `json:"create,omitempty"`
	ModelID          string   `json:"model_id,omitempty"`
	ModelScope       string   `json:"model_scope,omitempty"`
	EnvironmentID    string   `json:"environment_id,omitempty"`
	SystemPrompt     *string  `json:"system_prompt,omitempty"`
	AddSkillIDs      []string `json:"add_skill_ids,omitempty"`
	AddCLIBindingIDs []string `json:"add_cli_binding_ids,omitempty"`
}

func (a *Assistant) registerProjectActions() {
	register(a, "list_projects", "查找项目", "列出 cclow 项目名称和 ID。", map[string]any{}, nil, a.listProjects)
	register(a, "inspect_project", "读取项目配置", "读取项目中的 Agent、环境、Skill、CLI、飞书接入和模型 ID。", map[string]any{"project_id": schemaString}, []string{"project_id"}, a.inspectProject)
	register(a, "create_project", "创建项目", "创建新项目。ID 使用字母、数字、下划线和连字符。", map[string]any{"id": schemaString, "name": schemaString, "description": schemaString}, []string{"id", "name"}, a.createProject)
	register(a, "configure_agent", "保存 Agent 配置", "更新或显式创建已有项目的 Agent。add_skill_ids 使用项目 Skill 的资源 ID，添加项保留已有配置。model_scope 可选 platform 或 project。", map[string]any{
		"project_id": schemaString, "agent_id": schemaString, "create": map[string]any{"type": "boolean"}, "model_id": schemaString, "model_scope": map[string]any{"type": "string", "enum": []string{"platform", "project"}}, "environment_id": schemaString, "system_prompt": schemaString, "add_skill_ids": schemaStrings, "add_cli_binding_ids": schemaStrings,
	}, []string{"project_id", "agent_id"}, a.configureAgent)
}

func (a *Assistant) listProjects(ctx context.Context, _ *actionContext, _ struct{}) (result, error) {
	ids, err := a.manager.Store.ControlTenantIDs(ctx)
	if err != nil {
		return result{}, err
	}
	projects := make([]map[string]any, 0, min(100, len(ids)))
	for _, id := range ids[:min(100, len(ids))] {
		r, err := a.manager.Get(ctx, id, "tenant", id)
		if err != nil {
			if core.AsError(err).HTTPStatus == 404 {
				continue
			}
			return result{}, err
		}
		item := fields(r, "name", "enabled")
		projects = append(projects, item)
	}
	return result{data: projects, message: fmt.Sprintf("找到 %d 个项目", len(projects))}, nil
}

func fields(r core.ControlResource, names ...string) map[string]any {
	var body map[string]json.RawMessage
	_ = json.Unmarshal(r.Body, &body)
	view := map[string]any{"id": r.ID, "version": r.Version}
	for _, name := range names {
		if value, ok := body[name]; ok {
			view[name] = value
		}
	}
	return view
}

func (a *Assistant) inspectProject(ctx context.Context, state *actionContext, in projectQuery) (result, error) {
	p, err := a.project(ctx, state, in.ProjectID)
	if err != nil {
		return result{}, err
	}
	all, err := a.manager.Store.ListResources(ctx, p.TenantID)
	if err != nil {
		return result{}, err
	}
	resources := map[string][]map[string]any{}
	for _, r := range all {
		if r.Retired || len(resources[r.Kind]) >= 128 {
			continue
		}
		var item map[string]any
		switch r.Kind {
		case "agents":
			item = fields(r, "model_ref", "model_profile_id", "environment_id", "skill_names", "cli_binding_ids", "mcp_server_ids", "knowledge_source_ids")
		case "skills":
			item = fields(r, "platform_ref", "cli_requirements")
		case "cli-bindings":
			item = fields(r, "environment_id", "provides", "version_constraint", "auth")
		case "model-profiles":
			item = fields(r, "model_id", "disabled")
		case "channel-bindings":
			item = fields(r, "kind", "agent_id", "disabled")
		case "environments":
			item = fields(r, "driver")
		case "mcp-servers", "knowledge-sources":
			item = fields(r)
		default:
			continue
		}
		resources[r.Kind] = append(resources[r.Kind], item)
	}
	accounts, err := a.manager.ListCLIConnections(ctx, p)
	if err != nil {
		return result{}, err
	}
	for _, account := range accounts {
		if account.Mode == "project" && len(resources["cli-accounts"]) < 128 {
			resources["cli-accounts"] = append(resources["cli-accounts"], map[string]any{
				"id": account.ID, "provider_id": account.ProviderID, "status": account.Status, "expires_at": account.ExpiresAt,
			})
		}
	}
	return result{data: resources, message: "已读取项目 " + p.TenantID + " 的配置"}, nil
}

func (a *Assistant) createProject(ctx context.Context, state *actionContext, in projectCreate) (result, error) {
	if !config.ValidID(in.ID) || strings.TrimSpace(in.Name) == "" {
		return result{}, core.Invalid("INVALID_PROJECT", "project ID and name are required")
	}
	p := state.admin
	p.TenantID = in.ID
	r, err := a.save(ctx, state, p, "tenant", in.ID, in, 0)
	if err != nil {
		return result{}, err
	}
	return result{data: fields(r, "name"), message: "已创建项目 " + r.ID}, nil
}

func (a *Assistant) configureAgent(ctx context.Context, state *actionContext, in agentUpdate) (result, error) {
	if !config.ValidID(in.AgentID) || len(in.AddSkillIDs) > 128 || len(in.AddCLIBindingIDs) > 128 {
		return result{}, core.Invalid("INVALID_AGENT_CONFIGURATION", "a valid Agent ID and at most 128 additions of each kind are required")
	}
	p, err := a.project(ctx, state, in.ProjectID)
	if err != nil {
		return result{}, err
	}
	current, lookupErr := a.manager.Get(ctx, p.TenantID, "agents", in.AgentID)
	var agent config.Agent
	if lookupErr != nil {
		if !in.Create || core.AsError(lookupErr).HTTPStatus != 404 {
			return result{}, lookupErr
		}
		agent.ID = in.AgentID
		if in.ModelID == "" {
			in.ModelID = state.modelID
		}
	} else {
		if in.Create {
			return result{}, core.Conflict("AGENT_ALREADY_EXISTS", "Agent already exists; update the existing Agent")
		}
		if err := json.Unmarshal(current.Body, &agent); err != nil {
			return result{}, err
		}
	}
	if in.ModelID != "" {
		scope := in.ModelScope
		if scope == "" {
			scope = core.ScopePlatform
		}
		if scope != core.ScopePlatform && scope != core.ScopeProject {
			return result{}, core.Invalid("INVALID_MODEL_SCOPE", "select platform or project model scope")
		}
		agent.ModelRef = &core.ModelRef{Scope: scope, ID: in.ModelID}
		agent.ModelProfileID = ""
	} else if in.ModelScope != "" {
		return result{}, core.Invalid("INVALID_MODEL_REFERENCE", "model_id is required when specifying model_scope")
	}
	if in.EnvironmentID != "" {
		agent.EnvironmentID = in.EnvironmentID
	}
	if in.SystemPrompt != nil {
		agent.SystemPrompt = *in.SystemPrompt
	}
	for _, id := range in.AddSkillIDs {
		r, err := a.manager.Get(ctx, p.TenantID, "skills", id)
		if err != nil {
			return result{}, err
		}
		pkg, err := a.manager.SkillPackage(ctx, r)
		if err != nil {
			return result{}, err
		}
		if !slices.Contains(agent.SkillNames, pkg.Name) {
			agent.SkillNames = append(agent.SkillNames, pkg.Name)
		}
	}
	for _, id := range in.AddCLIBindingIDs {
		if !slices.Contains(agent.CLIBindingIDs, id) {
			agent.CLIBindingIDs = append(agent.CLIBindingIDs, id)
		}
	}
	r, err := a.save(ctx, state, p, "agents", in.AgentID, agent, current.Version)
	if err != nil {
		return result{}, err
	}
	return result{data: fields(r, "model_ref", "environment_id", "skill_names", "cli_binding_ids"), message: "已保存项目 " + p.TenantID + " 的 Agent " + r.ID}, nil
}
