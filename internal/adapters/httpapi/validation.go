package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func knownKind(k string) bool {
	switch k {
	case "tenant", "agent", "model", "skill", "cli", "account", "mcp", "feishu", "secret":
		return true
	}
	return false
}
func invalid(s string) error { return fmt.Errorf("%w: %s", domain.ErrInvalid, s) }
func targetTenant(t string, ref domain.Ref) string {
	if ref.Scope == "platform" {
		return ""
	}
	return t
}
func refFrom(r domain.Resource) domain.Ref {
	scope := "project"
	if r.Tenant == "" {
		scope = "platform"
	}
	return domain.Ref{Scope: scope, ID: r.ID}
}
func sameRef(tenant string, a, b domain.Ref) bool {
	return a.ID == b.ID && targetTenant(tenant, a) == targetTenant(tenant, b)
}
func (a *API) findRef(ctx context.Context, t, kind string, ref domain.Ref) (domain.Resource, error) {
	var r domain.Resource
	if !resourceID.MatchString(ref.ID) || (ref.Scope != "" && ref.Scope != "project" && ref.Scope != "platform") {
		return r, invalid("invalid " + kind + " reference")
	}
	r, e := a.Store.GetResource(ctx, targetTenant(t, ref), kind, ref.ID, 0)
	if e != nil || !r.Enabled {
		return r, invalid(kind + " unavailable: " + ref.ID)
	}
	return r, nil
}

func (a *API) validateCLIServiceAccount(ctx context.Context, tenant string, cli domain.Resource, id string) error {
	resource, err := a.findRef(ctx, tenant, "account", domain.Ref{ID: id})
	if err != nil {
		return err
	}
	var account domain.Account
	if json.Unmarshal(resource.Data, &account) != nil || account.Owner != "" || account.Managed || account.Profile != "" || account.Provider != refFrom(cli).Scope+":"+cli.ID {
		return invalid("service account does not match the CLI")
	}
	return nil
}

func validateModelConfig(v domain.ModelConfig) error {
	if v.Model == "" || (v.Provider != "demo" && !validEndpoint(v.Endpoint)) {
		return invalid("model ID and valid endpoint are required")
	}
	if v.Protocol != "" && v.Protocol != "responses" && v.Protocol != "demo" {
		return invalid("unsupported model protocol")
	}
	if v.ContextWindow < 0 {
		return invalid("invalid model context window")
	}
	return nil
}

func (a *API) validateResource(ctx context.Context, r *domain.Resource) error {
	switch r.Kind {
	case "tenant":
		if r.Tenant != "" {
			return invalid("project definitions are platform resources")
		}
	case "agent":
		if r.Tenant == "" {
			return invalid("agent must belong to a project")
		}
		var v domain.Agent
		if json.Unmarshal(r.Data, &v) != nil {
			return invalid("malformed agent")
		}
		return a.validateAgent(ctx, r.Tenant, v)
	case "model":
		var v domain.ModelConfig
		if json.Unmarshal(r.Data, &v) != nil {
			return invalid("model ID and valid endpoint are required")
		}
		return validateModelConfig(v)
	case "secret":
		var b struct {
			Value string `json:"value"`
		}
		if a.Secrets == nil || json.Unmarshal(r.Data, &b) != nil {
			return invalid("credential configuration unavailable")
		}
		c, e := a.Secrets.Seal(r.Tenant, r.ID, b.Value)
		if e != nil {
			return e
		}
		r.Data, _ = json.Marshal(map[string]string{"ciphertext": c})
	case "skill":
		var s domain.SkillConfig
		if json.Unmarshal(r.Data, &s) != nil || strings.TrimSpace(s.Text) == "" || len(s.Text) > 256<<10 {
			return invalid("valid SKILL.md content is required")
		}
		if s.CLIOnly && r.Tenant != "" {
			return invalid("CLI companion Skills are platform resources")
		}
		if r.Tenant == "" && r.Enabled {
			return a.checkRelease(ctx, *r, &s)
		}
	case "cli":
		var cli domain.CLIConfig
		if json.Unmarshal(r.Data, &cli) != nil || cli.Entry == "" || cli.Version == "" {
			return invalid("CLI entry and version are required")
		}
		if r.Enabled && a.Files != nil {
			if e := a.Files.CheckCLI(ctx, cli); e != nil {
				return invalid("CLI version check failed: " + e.Error())
			}
		}
		if cli.Skill != nil {
			sr, e := a.findRef(ctx, r.Tenant, "skill", *cli.Skill)
			if e != nil {
				return e
			}
			var sk domain.SkillConfig
			if e = json.Unmarshal(sr.Data, &sk); e != nil || sr.Tenant != "" || !sk.CLIOnly {
				return invalid("invalid paired Skill")
			}
			if r.Tenant == "" && r.Enabled {
				return a.checkRelease(ctx, *r, &sk)
			}
		}
	case "account":
		var acc domain.Account
		if r.Tenant == "" || json.Unmarshal(r.Data, &acc) != nil || !strings.HasPrefix(acc.Provider, "project:") && !strings.HasPrefix(acc.Provider, "platform:") {
			return invalid("account must belong to a project and have an associated CLI")
		}
		if acc.Profile != "" {
			return invalid("CLI 账号凭证必须通过数据库配置")
		}
		if acc.FeishuBindingID != "" {
			return invalid("飞书应用账号由机器人配置管理")
		}
		if acc.Managed || acc.ProjectUserID != "" || acc.UserIssuer != "" || acc.Metadata != nil || acc.AuthorizedAt != nil {
			return invalid("个人授权信息由 CLI 授权流程生成")
		}
		if r.Version > 0 {
			old, err := a.Store.GetResource(ctx, r.Tenant, r.Kind, r.ID, 0)
			if err != nil {
				return err
			}
			var prior domain.Account
			if json.Unmarshal(old.Data, &prior) == nil && prior.Managed {
				return invalid("请在项目用户页面管理个人授权")
			}
		}
	case "mcp":
		var m domain.MCPConfig
		if r.Tenant == "" || json.Unmarshal(r.Data, &m) != nil {
			return invalid("MCP must belong to a project")
		}
		if m.Mode == "http" {
			if !validEndpoint(m.Endpoint) {
				return invalid("invalid MCP endpoint")
			}
		} else if m.Mode != "stdio" || strings.TrimSpace(m.Command) == "" {
			return invalid("stdio requires a registered program")
		}
	case "feishu":
		var b struct {
			AppID   string `json:"app_id"`
			Secret  string `json:"secret_ref"`
			AgentID string `json:"agent_id"`
		}
		if r.Tenant == "" || json.Unmarshal(r.Data, &b) != nil || !resourceID.MatchString(b.AppID) || b.Secret == "" {
			return invalid("Feishu requires App ID and credential reference")
		}
		if _, e := a.findRef(ctx, r.Tenant, "agent", domain.Ref{ID: b.AgentID}); e != nil {
			return e
		}
		if !r.Enabled {
			return nil
		}
		ts, e := a.Store.ListResources(ctx, "", "tenant")
		if e != nil {
			return e
		}
		for _, t := range ts {
			bs, e := a.Store.ListResources(ctx, t.ID, "feishu")
			if e != nil {
				return e
			}
			for _, x := range bs {
				if !x.Enabled || x.ID == r.ID && t.ID == r.Tenant {
					continue
				}
				var f struct {
					AppID string `json:"app_id"`
				}
				if json.Unmarshal(x.Data, &f) == nil && f.AppID == b.AppID {
					return invalid("this Feishu App ID already has an active binding")
				}
			}
		}
	}
	return nil
}
func dependencies(tenant string, s domain.SkillConfig, v domain.Agent) error {
	for _, b := range []struct {
		need []domain.Ref
		has  []domain.Binding
		name string
	}{{s.RequiresCLI, v.CLI, "CLI"}, {s.RequiresMCP, v.MCP, "MCP"}} {
		for _, x := range b.need {
			ok := false
			for _, present := range b.has {
				if sameRef(tenant, x, present.Ref) {
					ok = true
				}
			}
			if !ok {
				return invalid("Skill requires " + b.name + " " + x.ID)
			}
		}
	}
	return nil
}
func (a *API) checkRelease(ctx context.Context, next domain.Resource, s *domain.SkillConfig) error {
	ts, e := a.Store.ListResources(ctx, "", "tenant")
	if e != nil {
		return e
	}
	var impacted []string
	for _, t := range ts {
		if !t.Enabled {
			continue
		}
		rs, e := a.Store.ListResources(ctx, t.ID, "agent")
		if e != nil {
			return e
		}
		for _, ar := range rs {
			var v domain.Agent
			if !ar.Enabled || json.Unmarshal(ar.Data, &v) != nil {
				continue
			}
			found := false
			if next.Kind == "skill" {
				for _, x := range v.Skills {
					if sameRef(t.ID, x, refFrom(next)) {
						found = true
					}
				}
			}
			for _, b := range v.CLI {
				if next.Kind == "cli" {
					if sameRef(t.ID, b.Ref, refFrom(next)) {
						found = true
					}
					continue
				}
				cr, e := a.findRef(ctx, t.ID, "cli", b.Ref)
				if e != nil {
					continue
				}
				var cli domain.CLIConfig
				if json.Unmarshal(cr.Data, &cli) == nil && cli.Skill != nil && sameRef(t.ID, *cli.Skill, refFrom(next)) {
					found = true
				}
			}
			if found {
				if e = dependencies(t.ID, *s, v); e != nil {
					impacted = append(impacted, t.ID+"/"+ar.ID+" ("+e.Error()+")")
				}
			}
		}
	}
	if len(impacted) > 0 {
		return invalid("release would break: " + strings.Join(impacted, ", "))
	}
	return nil
}
func (a *API) validateAgent(ctx context.Context, t string, v domain.Agent) error {
	model, e := a.findRef(ctx, t, "model", v.Model)
	if e != nil {
		return e
	}
	var mc domain.ModelConfig
	if json.Unmarshal(model.Data, &mc) != nil {
		return invalid("model configuration is invalid")
	}
	if _, e = runtime.EffectivePolicy(v.Policy, mc.ContextWindow); e != nil {
		return e
	}
	if v.SummaryModel != nil {
		if _, e = a.findRef(ctx, t, "model", *v.SummaryModel); e != nil {
			return e
		}
	}
	skills := append([]domain.Ref(nil), v.Skills...)
	for _, ref := range v.Skills {
		r, e := a.findRef(ctx, t, "skill", ref)
		if e != nil {
			return e
		}
		var cfg domain.SkillConfig
		if json.Unmarshal(r.Data, &cfg) != nil || cfg.CLIOnly {
			return invalid("bind a CLI companion Skill through its CLI")
		}
	}
	seenCLI := map[string]bool{}
	seenMCP := map[string]bool{}
	for _, b := range v.CLI {
		k := targetTenant(t, b.Ref) + "/" + b.Ref.ID
		if seenCLI[k] {
			return invalid("duplicate CLI binding")
		}
		seenCLI[k] = true
		rc, e := a.findRef(ctx, t, "cli", b.Ref)
		if e != nil {
			return e
		}
		var cli domain.CLIConfig
		if json.Unmarshal(rc.Data, &cli) != nil {
			return invalid("invalid CLI configuration")
		}
		if cli.Skill != nil {
			skills = append(skills, *cli.Skill)
		}
		if b.Mode == "service" {
			if err := a.validateCLIServiceAccount(ctx, t, rc, b.Account); err != nil {
				return err
			}
		} else if b.Mode != "" && b.Mode != "none" && b.Mode != "personal" {
			return invalid("unrecognized CLI account mode")
		}
		if b.BackgroundAccount != "" {
			if err := a.validateCLIServiceAccount(ctx, t, rc, b.BackgroundAccount); err != nil {
				return fmt.Errorf("后台定时任务账号 %q: %w", b.BackgroundAccount, err)
			}
		}
	}
	for _, b := range v.MCP {
		k := targetTenant(t, b.Ref) + "/" + b.Ref.ID
		if seenMCP[k] {
			return invalid("duplicate MCP binding")
		}
		seenMCP[k] = true
		m, e := a.findRef(ctx, t, "mcp", b.Ref)
		if e != nil {
			return e
		}
		var cfg domain.MCPConfig
		if json.Unmarshal(m.Data, &cfg) != nil {
			return invalid("invalid MCP configuration")
		}
		existing := map[string]bool{}
		for _, x := range cfg.Tools {
			if x.RemoteName != "" {
				existing[x.RemoteName] = true
			}
		}
		for _, n := range b.Tools {
			if !existing[n] {
				return invalid("MCP tool is missing: " + n)
			}
		}
	}
	for _, ref := range skills {
		s, e := a.findRef(ctx, t, "skill", ref)
		if e != nil {
			return e
		}
		var sk domain.SkillConfig
		if json.Unmarshal(s.Data, &sk) != nil {
			return invalid("invalid Skill")
		}
		if e = dependencies(t, sk, v); e != nil {
			return e
		}
	}
	return nil
}
func (a *API) checkResource(ctx context.Context, c *app.RequestContext) error {
	var b struct {
		Tenant string `json:"tenant_id"`
		Kind   string `json:"kind"`
		ID     string `json:"id"`
	}
	if !decode(c, &b) {
		return nil
	}
	r, e := a.Store.GetResource(ctx, b.Tenant, b.Kind, b.ID, 0)
	if e != nil {
		return e
	}
	switch b.Kind {
	case "agent":
		var v domain.Agent
		if json.Unmarshal(r.Data, &v) != nil {
			return domain.ErrInvalid
		}
		if e = a.validateAgent(ctx, b.Tenant, v); e != nil {
			return e
		}
	case "cli":
		var v domain.CLIConfig
		if json.Unmarshal(r.Data, &v) != nil {
			return domain.ErrInvalid
		}
		if e = a.Files.CheckCLI(ctx, v); e != nil {
			return invalid(e.Error())
		}
	case "model":
		var v domain.ModelConfig
		if json.Unmarshal(r.Data, &v) != nil {
			return domain.ErrInvalid
		}
		key := ""
		if v.Secret != "" {
			key, e = a.Secrets.SecretForResource(ctx, r, v.Secret)
			if e != nil {
				return invalid(e.Error())
			}
		}
		res, e := a.generateConnectivitySample(ctx, v, key)
		if e != nil {
			return invalid(e.Error())
		}
		c.JSON(200, map[string]any{"ok": true, "message": res.Text})
		return nil
	case "mcp":
		var v domain.MCPConfig
		if json.Unmarshal(r.Data, &v) != nil {
			return domain.ErrInvalid
		}
		key := ""
		env := map[string]string{}
		if v.Secret != "" {
			key, e = a.Secrets.SecretForResource(ctx, r, v.Secret)
			if e != nil {
				return invalid(e.Error())
			}
		}
		for k, ref := range v.Env {
			env[k], e = a.Secrets.SecretForResource(ctx, r, ref)
			if e != nil {
				return invalid(e.Error())
			}
		}
		tools, e := a.MCP.Discover(ctx, b.Tenant, v, key, env)
		if e != nil {
			return invalid(e.Error())
		}
		c.JSON(200, map[string]any{"ok": true, "tools": tools})
		return nil
	case "feishu":
		checker, ok := a.Feishu.(interface {
			Check(context.Context, domain.Resource) (map[string]any, error)
		})
		if !ok {
			return invalid("Feishu adapter is unavailable")
		}
		result, e := checker.Check(ctx, r)
		if e != nil {
			return invalid(e.Error())
		}
		c.JSON(200, result)
		return nil
	case "skill":
		var v domain.SkillConfig
		if json.Unmarshal(r.Data, &v) != nil || v.Text == "" {
			return invalid("invalid skill contents")
		}
		if r.Tenant == "" {
			if e = a.checkRelease(ctx, r, &v); e != nil {
				return e
			}
		}
	default:
		return invalid("this resource has no check")
	}
	c.JSON(200, map[string]any{"ok": true, "message": "检查通过"})
	return nil
}
