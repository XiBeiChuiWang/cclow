package httpapi

import (
	"context"
	"strconv"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
)

func (a *api) conversation(ctx context.Context, p core.Principal, id string) (core.Conversation, error) {
	v, e := a.store.GetConversation(ctx, p.TenantID, id)
	if e == nil && !p.Allows(v.AgentID, v.BindingID) {
		e = core.NotFound()
	}
	return v, e
}
func (a *api) run(ctx context.Context, p core.Principal, id string) (core.Run, error) {
	v, e := a.store.GetRun(ctx, p.TenantID, id)
	if e == nil && !p.Allows(v.AgentID, v.BindingID) {
		e = core.NotFound()
	}
	return v, e
}
func replay(c *app.RequestContext, yes bool) {
	if yes {
		c.Response.Header.Set("Idempotency-Replayed", "true")
	}
}
func (a *api) createConversation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in core.CreateConversation
	if e = body(c, &in); e != nil {
		return e
	}
	if len(in.Title) > 512 || len(in.ExternalContextKey) > 512 {
		return core.Invalid("INVALID_INPUT", "title or external context key exceeds 512 bytes")
	}
	if e = metadata(in.Metadata); e != nil {
		return e
	}
	cfg, e := a.cfg.Resolve(p.TenantID, in.BindingID, in.AgentID)
	if e != nil {
		return e
	}
	if cfg.BindingKind != "" && cfg.BindingKind != "api" {
		return core.Invalid("INVALID_BINDING_KIND", "API conversations require an API binding")
	}
	in.AgentID = cfg.AgentID
	if !p.Allows(in.AgentID, in.BindingID) {
		return core.NotFound()
	}
	v, dup, e := a.store.CreateConversation(ctx, p, in, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	c.Response.Header.Set("Location", "/v1/conversations/"+v.ID)
	writeJSON(c, 201, v)
	return nil
}
func (a *api) getConversation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.conversation(ctx, p, c.Param("conversation_id"))
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, v)
	}
	return nil
}
func (a *api) listConversations(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	v, e := a.store.ListConversations(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}
func (a *api) submitRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in core.CreateRun
	if e = body(c, &in); e != nil {
		return e
	}
	if len(in.SourceRequestID) == 0 || len(in.SourceRequestID) > 256 {
		return core.Invalid("INVALID_INPUT", "source_request_id (1-256 bytes) is required")
	}
	if e = in.Input.Validate(); e != nil {
		return e
	}
	if e = metadata(in.Metadata); e != nil {
		return e
	}
	conv, e := a.conversation(ctx, p, c.Param("conversation_id"))
	if e != nil {
		return e
	}
	cfg, e := a.cfg.Resolve(p.TenantID, conv.BindingID, conv.AgentID)
	if e != nil {
		return e
	}
	in.AllowTenantFiles = tenantFileAccess(c, p)
	v, dup, e := a.store.SubmitRun(ctx, p, conv.ID, in, key, cfg)
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	c.Response.Header.Set("Location", "/v1/runs/"+v.ID)
	writeJSON(c, 202, v)
	return nil
}
func (a *api) getRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.run(ctx, p, c.Param("run_id"))
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, v)
	}
	return nil
}
func (a *api) listRuns(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	if o.ConversationID != "" {
		if _, e = a.conversation(ctx, p, o.ConversationID); e != nil {
			return e
		}
	}
	v, e := a.store.ListRuns(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}
func (a *api) cancelRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if len(c.Request.Body()) > 0 {
		if e = body(c, &struct{}{}); e != nil {
			return e
		}
	}
	if _, e = a.run(ctx, p, c.Param("run_id")); e != nil {
		return e
	}
	v, dup, e := a.store.RequestCancel(ctx, p, c.Param("run_id"), key)
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	writeJSON(c, 202, v)
	return nil
}
func (a *api) messages(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	n, e := limit(c)
	if e != nil {
		return e
	}
	after, e := parseMessageCursor(c.Query("cursor"), p.TenantID, id)
	if e != nil {
		return e
	}
	items, e := a.store.Messages(ctx, p.TenantID, id, after, n+1)
	if e != nil {
		return e
	}
	out := core.Page[core.Message]{Items: items}
	if len(items) > n {
		out.Items = items[:n]
		out.HasMore = true
		seq, _ := strconv.ParseInt(out.Items[n-1].Seq, 10, 64)
		out.NextCursor = encodeMessageCursor(p.TenantID, id, seq)
	}
	writeJSON(c, 200, out)
	return nil
}
func (a *api) snapshot(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	n, e := limit(c)
	if e != nil {
		return e
	}
	v, e := a.store.Snapshot(ctx, p.TenantID, id, n)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}
func (a *api) catalog(_ context.Context, c *app.RequestContext, p core.Principal) error {
	items := []map[string]any{}
	live, e := a.cfg.Current()
	if e != nil {
		return e
	}
	for _, t := range live.Tenants {
		if t.ID != p.TenantID {
			continue
		}
		for _, ag := range t.Agents {
			bindings := []string{}
			for _, b := range t.Bindings {
				if !p.Allows(ag.ID, b.ID) {
					continue
				}
				if _, e := a.cfg.Resolve(t.ID, b.ID, ag.ID); e == nil {
					bindings = append(bindings, b.ID)
				}
			}
			if len(bindings) == 0 {
				continue
			}
			item := map[string]any{"id": ag.ID, "binding_ids": bindings, "input_types": []string{"text", "file_ref"}, "max_steps": ag.MaxSteps, "max_run_seconds": ag.MaxRunSeconds}
			if c.Param("agent_id") == ag.ID {
				writeJSON(c, 200, item)
				return nil
			}
			items = append(items, item)
		}
	}
	if c.Param("agent_id") != "" {
		return core.NotFound()
	}
	writeJSON(c, 200, core.Page[map[string]any]{Items: items})
	return nil
}
func (a *api) info(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	features := []string{"conversations", "async_runs", "cancellation", "durable_events", "sse", "snapshot", "automatic_compaction", "manual_compaction", "operations"}
	if a.artifacts != nil {
		features = append(features, "artifacts", "input_files")
	}
	live, e := a.cfg.Current()
	if e != nil {
		return e
	}
	if a.control != nil && a.controlErr == nil {
		features = append(features, "configuration", "execution_diagnostics", "schedules", "explicit_resolutions", "resource_checks")
		if a.control.Vault != nil {
			features = append(features, "managed_secrets")
		}
	}
	for _, t := range live.Tenants {
		if t.ID == p.TenantID && len(t.SkillPackages) > 0 {
			features = append(features, "skills")
		}
		if t.ID == p.TenantID && len(t.MCPServers) > 0 {
			features = append(features, "mcp")
		}
		if t.ID == p.TenantID && len(t.ProcessTools) > 0 {
			features = append(features, "process_tools")
		}
		if t.ID == p.TenantID && len(t.KnowledgeSources) > 0 {
			features = append(features, "retrieval")
		}
		if t.ID == p.TenantID && t.Execution != nil {
			features = append(features, "tools", "cli", "scripts", "workspace_files")
			break
		}
	}

	limits := live.Limits.WithDefaults()
	if a.control != nil {
		limits, e = a.control.Store.TenantRuntimeLimits(ctx, p.TenantID)
		if e != nil {
			return e
		}
	}
	writeJSON(c, 200, map[string]any{"api_version": "v1", "event_schema_version": 1, "features": features, "subject_types": []string{"application"}, "pagination": map[string]int{"default_limit": 20, "max_limit": 100}, "idempotency_retention": "until_explicit_cleanup", "runtime_limits": limits, "limits": map[string]int{"request_bytes": 1 << 20, "upload_bytes": 20 << 20, "text_bytes": 256 << 10, "max_active_runs": limits.MaxActiveRuns}})
	return nil
}
