package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func scopeTenant(tenant, scope string) (string, error) {
	switch scope {
	case "platform":
		return "", nil
	case "", "project":
		return tenant, nil
	default:
		return "", fmt.Errorf("%w: invalid resource scope %q", domain.ErrInvalid, scope)
	}
}
func (w *Worker) resource(ctx context.Context, tenant, kind string, ref domain.Ref, version int64) (domain.Resource, error) {
	tenant, e := scopeTenant(tenant, ref.Scope)
	if e != nil {
		return domain.Resource{}, e
	}
	r, e := w.Store.GetResource(ctx, tenant, kind, ref.ID, version)
	if e != nil {
		return r, e
	}
	if !r.Enabled {
		return r, fmt.Errorf("%w: %s %s is disabled", domain.ErrInvalid, kind, ref.ID)
	}
	return r, nil
}
func toolName(prefix string, parts ...string) string {
	raw := prefix + "_" + strings.Join(parts, "_")
	out := make([]byte, 0, len(raw))
	for _, c := range raw {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			out = append(out, byte(c))
		} else {
			out = append(out, '_')
		}
	}
	if len(out) > 64 || string(out) != raw {
		h := sha256.Sum256([]byte(raw))
		return string(out[:min(50, len(out))]) + "_" + hex.EncodeToString(h[:6])
	}
	return string(out)
}
func schema(raw string) json.RawMessage { return json.RawMessage(raw) }
func withResource(t domain.ToolDefinition, kind string, r domain.Resource) domain.ToolDefinition {
	t.Kind = kind
	t.ResourceID = r.ID
	t.Revision = r.Version
	t.Scope = "project"
	if r.Tenant == "" {
		t.Scope = "platform"
	}
	return t
}
func (w *Worker) definitions(ctx context.Context, r domain.Run, a domain.Agent) ([]domain.ToolDefinition, error) {
	var out []domain.ToolDefinition
	seen := map[string]bool{}
	skills := append([]domain.Ref(nil), a.Skills...)
	appendOne := func(t domain.ToolDefinition) error {
		if seen[t.Name] {
			return fmt.Errorf("duplicate tool %s", t.Name)
		}
		seen[t.Name] = true
		out = append(out, t)
		return nil
	}
	for _, b := range a.CLI {
		res, e := w.resource(ctx, r.Tenant, "cli", b.Ref, 0)
		if e != nil {
			return nil, e
		}
		var c domain.CLIConfig
		if e = json.Unmarshal(res.Data, &c); e != nil {
			return nil, e
		}
		mode, account := b.Mode, b.Account
		if b.BackgroundAccount != "" && r.Kind == "scheduled" && r.Schedule != nil && r.Schedule.AdminCreated && r.Schedule.Personal == nil {
			mode, account = "service", b.BackgroundAccount
		}
		t := withResource(domain.ToolDefinition{Name: toolName("cli", res.ID), Description: "Run the configured CLI " + res.Name, Schema: schema(`{"type":"object","properties":{"args":{"type":"array","items":{"type":"string"}}},"required":["args"]}`), Mode: mode, Account: account}, "cli", res)
		if e = appendOne(t); e != nil {
			return nil, e
		}
		if c.Skill != nil {
			skills = append(skills, *c.Skill)
		}
	}
	for _, b := range a.MCP {
		res, e := w.resource(ctx, r.Tenant, "mcp", b.Ref, 0)
		if e != nil {
			return nil, e
		}
		var c domain.MCPConfig
		if e = json.Unmarshal(res.Data, &c); e != nil {
			return nil, e
		}
		selected := map[string]bool{}
		for _, n := range b.Tools {
			selected[n] = true
		}
		for _, source := range c.Tools {
			n := source.RemoteName
			if n == "" || !selected[n] {
				continue
			}
			t := withResource(source, "mcp", res)
			t.Name = toolName("mcp", res.ID, n)
			if e = appendOne(t); e != nil {
				return nil, e
			}
			delete(selected, n)
		}
		if len(selected) > 0 {
			return nil, fmt.Errorf("MCP %s no longer advertises a selected tool", res.ID)
		}
	}
	usedSkills := map[string]bool{}
	for _, ref := range skills {
		tenant, e := scopeTenant(r.Tenant, ref.Scope)
		if e != nil {
			return nil, e
		}
		identity := tenant + "/" + ref.ID
		if usedSkills[identity] {
			continue
		}
		usedSkills[identity] = true
		res, e := w.resource(ctx, r.Tenant, "skill", ref, 0)
		if e != nil {
			return nil, e
		}
		var c domain.SkillConfig
		if e = json.Unmarshal(res.Data, &c); e != nil {
			return nil, e
		}
		for _, pair := range []struct {
			deps []domain.Ref
			bs   []domain.Binding
			kind string
		}{{c.RequiresCLI, a.CLI, "CLI"}, {c.RequiresMCP, a.MCP, "MCP"}} {
			for _, dep := range pair.deps {
				dependencyTenant, e := scopeTenant(r.Tenant, dep.Scope)
				if e != nil {
					return nil, e
				}
				found := false
				for _, b := range pair.bs {
					bindingTenant, e := scopeTenant(r.Tenant, b.Ref.Scope)
					if e == nil && b.Ref.ID == dep.ID && bindingTenant == dependencyTenant {
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("Skill %s requires %s %s", res.ID, pair.kind, dep.ID)
				}
			}
		}
		t := withResource(domain.ToolDefinition{Name: toolName("skill", res.ID), Description: "Read the Skill " + res.Name + ": " + c.Description, Schema: schema(`{"type":"object","properties":{"path":{"type":"string"},"offset":{"type":"integer","minimum":0,"description":"Byte offset reported by the previous page of this file"}}}`)}, "skill", res)
		if e = appendOne(t); e != nil {
			return nil, e
		}
	}
	for _, t := range []domain.ToolDefinition{
		{Name: "file_read", Kind: "file_read", Description: "Read a file in this conversation workspace", Schema: schema(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`)},
		{Name: "file_list", Kind: "file_list", Description: "List files in this conversation workspace", Schema: schema(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
		{Name: "file_write", Kind: "file_write", Description: "Write text to a workspace file", Schema: schema(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}`)},
		{Name: "file_publish", Kind: "file_publish", Description: "Publish an immutable workspace file to the caller", Schema: schema(`{"type":"object","properties":{"path":{"type":"string"},"name":{"type":"string"}},"required":["path"]}`)},
	} {
		if e := appendOne(t); e != nil {
			return nil, e
		}
	}
	if a.Shell {
		if e := appendOne(domain.ToolDefinition{Name: "shell", Kind: "shell", Description: "Run a shell command in the workspace", Schema: schema(`{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}`)}); e != nil {
			return nil, e
		}
	}
	if w.ScheduleTools != nil && isFeishuChat(r) {
		for _, t := range scheduleToolDefinitions() {
			if e := appendOne(t); e != nil {
				return nil, e
			}
		}
	}
	return out, nil
}
func (w *Worker) invocation(ctx context.Context, r domain.Run, c domain.ToolCall, check bool) (domain.Invocation, error) {
	in := domain.Invocation{Run: r, Call: c}
	d := c.Definition
	if check {
		if e := w.projectEnabled(ctx, r.Tenant); e != nil {
			return in, e
		}
		ar, e := w.Store.GetResource(ctx, r.Tenant, "agent", r.AgentID, 0)
		if e != nil || !ar.Enabled {
			return in, fmt.Errorf("Agent is unavailable")
		}
		var a domain.Agent
		if e = json.Unmarshal(ar.Data, &a); e != nil {
			return in, e
		}
		definitions, e := w.definitions(ctx, r, a)
		if e != nil {
			return in, e
		}
		allowed := false
		for _, active := range definitions {
			if active.Name == d.Name && active.Kind == d.Kind && active.ResourceID == d.ResourceID && active.Scope == d.Scope && active.Mode == d.Mode && active.Account == d.Account && active.RemoteName == d.RemoteName {
				allowed = true
				break
			}
		}
		if !allowed {
			return in, fmt.Errorf("tool authorization was removed or changed")
		}
	}
	if d.ResourceID != "" {
		tenant, e := scopeTenant(r.Tenant, d.Scope)
		if e != nil {
			return in, e
		}
		res, e := w.Store.GetResource(ctx, tenant, d.Kind, d.ResourceID, d.Revision)
		if e != nil {
			return in, e
		}
		in.Resource = res
	}
	if !check {
		return in, nil
	}
	for _, a := range r.Input.Attachments {
		if a.Mode == "model" {
			continue
		}
		if w.Files != nil {
			f, body, e := w.Files.OpenFile(ctx, r.Tenant, r.ConversationID, a.FileID)
			if e != nil {
				return in, e
			}
			body.Close()
			in.InputFiles = append(in.InputFiles, f)
		}
	}
	if d.Kind == "mcp" {
		var cfg domain.MCPConfig
		if e := json.Unmarshal(in.Resource.Data, &cfg); e != nil {
			return in, e
		}
		var e error
		if cfg.Secret != "" {
			in.Credential, e = w.secret(ctx, in.Resource, cfg.Secret)
			if e != nil {
				return in, fmt.Errorf("MCP service credential unavailable")
			}
		}
		in.Env = map[string]string{}
		for name, ref := range cfg.Env {
			v, e := w.secret(ctx, in.Resource, ref)
			if e != nil {
				return in, fmt.Errorf("MCP service credential unavailable")
			}
			in.Env[name] = v
		}
	}
	if d.Kind == "cli" {
		accounts := w.Accounts
		if accounts == nil {
			accounts = application.CatalogCLIAccounts{Catalog: w.Store, Secrets: w.Secrets}
		}
		credential, err := accounts.ResolveCLIAccount(ctx, cliPrincipal(r, d), d)
		if err != nil {
			return in, err
		}
		in.Env = credential.Env
		in.CLIInput = credential.Input
		in.CLIFailedWithoutEffect = credential.FailedWithoutEffect
		if credential.ReadOnlyCommand != nil || credential.Arguments != nil {
			var input struct {
				Args []string `json:"args"`
			}
			if err := json.Unmarshal(c.Arguments, &input); err != nil {
				return in, err
			}
			if credential.ReadOnlyCommand != nil {
				if result, handled := credential.ReadOnlyCommand(input.Args); handled {
					in.CLIResult = &domain.ToolResult{State: "succeeded", Text: result}
					return in, nil
				}
			}
			if credential.Arguments != nil {
				in.CLIArgs, err = credential.Arguments(input.Args)
				if err != nil {
					return in, err
				}
				if in.CLIArgs == nil {
					in.CLIArgs = []string{}
				}
			}
		}
	}
	return in, nil
}
