package control

import (
	"context"
	"encoding/json"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/XiBeiChuiWang/cclow/internal/mcpclient"
	"github.com/XiBeiChuiWang/cclow/internal/model"
	"github.com/XiBeiChuiWang/cclow/internal/retrieval"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
)

func (m *Manager) CreateCheck(ctx context.Context, p core.Principal, kind, id string, command core.CheckCommand, key string) (core.Operation, bool, error) {
	switch kind {
	case "model-profiles", "environments", "skills", "mcp-servers", "knowledge-sources", "channel-bindings":
	default:
		return core.Operation{}, false, core.NotFound()
	}
	if command.Probe != "" && (kind != "model-profiles" || command.Probe != "tool_call") || len(command.Query) > 8192 || command.Query != "" && kind != "knowledge-sources" {
		return core.Operation{}, false, core.Invalid("INVALID_CHECK", "unsupported check parameters")
	}
	r, e := m.Get(ctx, p.TenantID, kind, id)
	if e != nil {
		return core.Operation{}, false, e
	}
	snapshot, e := m.Snapshot(ctx)
	if e != nil {
		return core.Operation{}, false, e
	}
	cfg := core.AgentConfig{TenantID: p.TenantID}
	for _, t := range snapshot.Tenants {
		if t.ID != p.TenantID {
			continue
		}
		switch kind {
		case "model-profiles":
			for _, v := range t.Models {
				if v.ID == id {
					cfg.Model = v
				}
			}
		case "environments":
			for _, v := range t.Environments {
				if v.ID == id {
					v := v.ExecutionConfig
					cfg.Execution = &v
				}
			}
		case "mcp-servers":
			for _, v := range t.MCPServers {
				if v.ID == id {
					cfg.MCPServers = []core.MCPServer{v}
				}
			}
		case "knowledge-sources":
			for _, v := range t.KnowledgeSources {
				if v.ID == id {
					cfg.KnowledgeSources = []core.KnowledgeSource{v}
				}
			}
		case "channel-bindings":
			for _, v := range t.Bindings {
				if v.ID == id {
					cfg.BindingID = id
					cfg.BindingKind = v.Kind
					cfg.Feishu = v.Feishu
				}
			}
		}
	}
	return m.Store.CreateCheck(ctx, p, r, command, cfg, key)
}

type CheckRunner struct {
	manager  *Manager
	docker   *environment.Docker
	mcp      *mcpclient.Manager
	registry *skills.Registry
	model    *model.Client
	search   *retrieval.HTTP
	sender   *delivery.Sender
}

func NewCheckRunner(ctx context.Context, m *Manager) (*CheckRunner, error) {
	var base config.Config
	if e := json.Unmarshal(m.base, &base); e != nil {
		return nil, e
	}
	docker, e := environment.NewDocker(environment.Options{DataRoot: base.Environment.DataRoot, Socket: base.Environment.DockerSocket, Secrets: m.Secrets})
	if e != nil {
		return nil, e
	}
	mc, e := mcpclient.New(ctx, mcpclient.Options{DataRoot: base.Environment.DataRoot, DockerSocket: base.Environment.DockerSocket, Secrets: m.Secrets})
	if e != nil {
		return nil, e
	}
	reg, e := skills.NewRegistry(base.Environment.DataRoot)
	if e != nil {
		mc.Close()
		return nil, e
	}
	return &CheckRunner{m, docker, mc, reg, model.New(nil).WithSecrets(m.Secrets), retrieval.NewHTTP(nil).WithSecrets(m.Secrets), delivery.NewSender(nil).WithSecrets(m.Secrets)}, nil
}
func (r *CheckRunner) Close() error { return r.mcp.Close() }
func (r *CheckRunner) Run(ctx context.Context, j core.CheckJob) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ctx = core.WithCallScope(ctx, core.CallScope{OperationID: j.Operation.ID})
	enabled, e := r.manager.Store.TenantEnabled(ctx, j.Resource.TenantID)
	if e != nil {
		return nil, e
	}
	if !enabled {
		return nil, core.Conflict("TENANT_DISABLED", "tenant is disabled")
	}
	current, e := r.manager.Get(ctx, j.Resource.TenantID, j.Resource.Kind, j.Resource.ID)
	if e != nil {
		return nil, e
	}
	if j.Resource.Kind == "channel-bindings" {
		var b struct {
			Disabled bool `json:"disabled"`
		}
		json.Unmarshal(current.Body, &b)
		if b.Disabled {
			return nil, core.Conflict("BINDING_DISABLED", "binding is disabled")
		}
	}
	result := map[string]any{"resource_revision": j.Resource.RevisionID, "checked_at": time.Now().UTC()}
	switch j.Resource.Kind {
	case "model-profiles":
		cfg := j.Config.Model
		cfg.TimeoutSeconds = 30
		probeBudget := 64
		if cfg.Protocol == "openai_responses" {
			// Reasoning tokens share the output budget with the visible answer.
			probeBudget = 4096
		}
		cfg.MaxOutputTokens = min(cfg.MaxOutputTokens, probeBudget)
		if cfg.MaxOutputTokens < 1 {
			cfg.MaxOutputTokens = 16
		}
		req := core.ModelRequest{TenantID: j.Resource.TenantID, Purpose: "connectivity_check", Config: cfg, Messages: []core.ModelMessage{{Role: "user", Content: "Reply with OK."}}}
		if j.Command.Probe == "tool_call" {
			req.Messages[0].Content = "Call connectivity_probe with an empty object. This is a capability check."
			req.Tools = []core.ToolDefinition{{Name: "connectivity_probe", Description: "No-op connectivity probe", Parameters: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)}}
		}
		out, e := r.model.Generate(ctx, req, func(core.Delta) {})
		if e != nil {
			return nil, e
		}
		result["connected"] = true
		result["tool_call_observed"] = len(out.ToolCalls) > 0
		result["usage"] = out.Usage
	case "environments":
		if j.Config.Execution == nil {
			return nil, core.Invalid("ENVIRONMENT_REQUIRED", "execution profile unavailable")
		}
		cfg := j.Config
		x := *cfg.Execution
		x.CLIEnv = nil
		x.CLIMounts = nil
		x.Network = "none"
		x.TimeoutSeconds = min(x.TimeoutSeconds, 15)
		cfg.Execution = &x
		v := core.ToolInvocation{ID: core.NewID("check"), TenantID: j.Resource.TenantID, ConversationID: j.Operation.ID, RunID: j.Operation.ID, CreatedAt: time.Now().UTC(), ToolCall: core.ToolCall{Name: "shell", Arguments: `{"command":"python3 -c 'import os; assert os.getuid()!=0; assert not os.access(\"/\",os.W_OK); print(\"OK\")'"}`}}
		if e := r.docker.Prepare(ctx, v, cfg); e != nil {
			return nil, e
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			r.docker.Cancel(cleanup, v, cfg)
			r.docker.RemoveTask(cleanup, v, cfg)
		}()
		out, e := r.docker.Execute(ctx, v, cfg)
		if e != nil {
			return nil, e
		}
		if out.Error != nil {
			return nil, out.Error
		}
		if out.ExitCode != 0 || out.TimedOut {
			return nil, core.Invalid("ENVIRONMENT_CHECK_FAILED", "isolated environment probe failed")
		}
		result["isolated_execution"] = true
		result["cli_policy_validated"] = true
		result["cli_business_invoked"] = false
	case "mcp-servers":
		defs, e := r.mcp.ResolveDefinitions(ctx, j.Config, j.Operation.ID)
		if e != nil {
			return nil, e
		}
		defer r.mcp.Refresh(j.Resource.TenantID, j.Operation.ID)
		raw, _ := json.Marshal(defs)
		if e = r.manager.Store.PutCheckCapabilityCache(ctx, j, core.CapabilityCache{TenantID: j.Resource.TenantID, Kind: j.Resource.Kind, ResourceID: j.Resource.ID, ResourceRevision: j.Resource.RevisionID, DiscoveredAt: time.Now().UTC(), Data: raw}); e != nil {
			return nil, e
		}
		result["declaration_count"] = len(defs)
		result["connected"] = true
	case "knowledge-sources":
		if len(j.Config.KnowledgeSources) != 1 {
			return nil, core.NotFound()
		}
		source := j.Config.KnowledgeSources[0]
		query := j.Command.Query
		if query == "" {
			query = "connectivity probe"
		}
		out, e := r.search.Search(ctx, core.RetrievalRequest{Source: source, TenantScope: j.Resource.TenantID, SourceIDs: source.SourceIDs, Query: query, TopK: 1})
		if e != nil {
			return nil, e
		}
		result["connected"] = true
		result["hit_count"] = len(out.Hits)
		sources := []core.SourceReference{}
		for _, hit := range out.Hits {
			sources = append(sources, core.SourceReference{SourceID: hit.SourceID, DocumentID: hit.DocumentID, Title: hit.Title, URL: hit.URL})
		}
		result["sources"] = sources
	case "channel-bindings":
		if j.Config.BindingKind == "feishu" {
			if j.Config.Feishu == nil {
				return nil, core.NotFound()
			}
			if e := r.sender.CheckFeishu(ctx, j.Resource.TenantID, j.Config.Feishu); e != nil {
				return nil, e
			}
			result["token_obtained"] = true
		} else if j.Config.BindingKind == "webhook" {
			var b config.Binding
			json.Unmarshal(j.Resource.Body, &b)
			if b.Webhook == nil {
				return nil, core.NotFound()
			}
			for _, ref := range b.Webhook.Keys {
				if _, e := secret.Resolve(ctx, r.manager.Secrets, j.Resource.TenantID, "webhook", ref); e != nil {
					return nil, e
				}
			}
			result["credential_configuration_valid"] = true
		} else {
			result["configuration_valid"] = true
		}
		result["message_sent"] = false
	case "skills":
		var source core.SkillSource
		var body map[string]json.RawMessage
		json.Unmarshal(j.Resource.Body, &body)
		delete(body, "id")
		raw, _ := json.Marshal(body)
		json.Unmarshal(raw, &source)
		packages, e := r.registry.Snapshot(nil, []core.SkillSource{source})
		if e != nil {
			return nil, core.Invalid("INVALID_SKILL", "Skill package could not be prepared")
		}
		raw, _ = json.Marshal(packages)
		if e = r.manager.Store.PutCheckCapabilityCache(ctx, j, core.CapabilityCache{TenantID: j.Resource.TenantID, Kind: j.Resource.Kind, ResourceID: j.Resource.ID, ResourceRevision: j.Resource.RevisionID, DiscoveredAt: time.Now().UTC(), Data: raw}); e != nil {
			return nil, e
		}
		summaries := []map[string]any{}
		for _, p := range packages {
			summaries = append(summaries, map[string]any{"name": p.Name, "description": p.Description, "version": p.Version, "file_count": len(p.Files)})
		}
		result["packages"] = summaries
	default:
		return nil, core.NotFound()
	}
	return result, nil
}
