package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"strconv"
)

func (a *runtimeAPI) conversation(ctx context.Context, p core.Principal, id string) (core.Conversation, error) {
	return a.usecases.Conversation(ctx, p, id)
}
func (a *runtimeAPI) run(ctx context.Context, p core.Principal, id string) (core.Run, error) {
	return a.usecases.Run(ctx, p, id)
}
func replay(c *app.RequestContext, yes bool) {
	if yes {
		c.Response.Header.Set("Idempotency-Replayed", "true")
	}
}
func (a *runtimeAPI) createConversation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in core.CreateConversation
	if e = body(c, &in); e != nil {
		return e
	}
	if e = metadata(in.Metadata); e != nil {
		return e
	}
	v, dup, e := a.usecases.CreateConversation(ctx, p, in, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	c.Response.Header.Set("Location", "/v1/conversations/"+v.ID)
	writeJSON(c, 201, runtimeConversation(v))
	return nil
}
func (a *runtimeAPI) getConversation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.conversation(ctx, p, c.Param("conversation_id"))
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, runtimeConversation(v))
	}
	return nil
}
func (a *runtimeAPI) listConversations(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	v, e := a.store.ListConversations(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, mapPage(v, runtimeConversation))
	}
	return e
}
func (a *runtimeAPI) submitRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in core.CreateRun
	if e = body(c, &in); e != nil {
		return e
	}
	if e = metadata(in.Metadata); e != nil {
		return e
	}
	v, dup, e := a.usecases.Submit(ctx, p, c.Param("conversation_id"), in, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	c.Response.Header.Set("Location", "/v1/runs/"+v.ID)
	writeJSON(c, 202, RuntimeRunView(v))
	return nil
}
func (a *runtimeAPI) getRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.run(ctx, p, c.Param("run_id"))
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, RuntimeRunView(v))
	}
	return nil
}
func (a *runtimeAPI) listRuns(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
		writeJSON(c, 200, mapPage(v, func(r core.Run) RuntimeRunView { return RuntimeRunView(r) }))
	}
	return e
}
func (a *runtimeAPI) cancelRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
	v, dup, e := a.usecases.Cancel(ctx, p, c.Param("run_id"), key)
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	writeJSON(c, 202, RuntimeRunView(v))
	return nil
}
func (a *runtimeAPI) messages(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	n, e := limit(c)
	if e != nil {
		return e
	}
	after, e := parseMessageCursor(c.Query("cursor"), p, id)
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
		out.NextCursor = encodeMessageCursor(p, id, seq)
	}
	writeJSON(c, 200, out)
	return nil
}
func (a *runtimeAPI) snapshot(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
		writeJSON(c, 200, runtimeSnapshot(v))
	}
	return e
}
func (a *runtimeAPI) catalog(_ context.Context, c *app.RequestContext, p core.Principal) error {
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
				if b.Kind != "api" || b.Disabled || b.ID == "_debug" {
					continue
				}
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
func (a *runtimeAPI) info(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	features := []string{"conversations", "async_runs", "cancellation", "durable_events", "sse", "snapshot", "automatic_compaction", "manual_compaction", "operations"}
	if a.artifacts != nil {
		features = append(features, "artifacts", "input_files")
	}
	live, e := a.cfg.Current()
	if e != nil {
		return e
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
