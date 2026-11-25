package httpapi

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"strconv"
	"strings"
)

func (a *api) registerChecks(h *server.Hertz) {
	for _, kind := range []string{"model-profiles", "environments", "mcp-servers", "knowledge-sources", "channel-bindings", "skills"} {
		kind := kind
		suffix := "checks"
		if kind == "skills" {
			suffix = "refreshes"
		}
		h.POST("/v1/config/"+kind+"/:resource_id/"+suffix, a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
			if e := a.management(); e != nil {
				return e
			}
			key, e := commandKey(c)
			if e != nil {
				return e
			}
			var cmd core.CheckCommand
			if e = body(c, &cmd); e != nil {
				return e
			}
			op, dup, e := a.control.CreateCheck(ctx, p, kind, c.Param("resource_id"), cmd, key)
			if e != nil {
				return e
			}
			replay(c, dup)
			c.Response.Header.Set("Location", "/v1/operations/"+op.ID)
			writeJSON(c, 202, op)
			return nil
		}))
	}
	h.GET("/v1/config/mcp-servers/:resource_id/tools", a.wrap(a.cachedTools))
}
func (a *api) cachedTools(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	r, e := a.control.Get(ctx, p.TenantID, "mcp-servers", c.Param("resource_id"))
	if e != nil {
		return e
	}
	cache, e := a.control.Store.GetCapabilityCache(ctx, p.TenantID, r.Kind, r.ID)
	if e != nil {
		return e
	}
	var all []core.ToolDefinition
	if e = json.Unmarshal(cache.Data, &all); e != nil {
		return e
	}
	limit, e := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if e != nil || limit < 1 || limit > 100 {
		return core.Invalid("INVALID_LIMIT", "limit must be 1 to 100")
	}
	offset := 0
	if cur := c.Query("cursor"); cur != "" {
		parts := strings.Split(cur, ":")
		if len(parts) != 2 || parts[0] != cache.ResourceRevision {
			return core.Invalid("INVALID_CURSOR", "capability cache changed; restart pagination")
		}
		offset, e = strconv.Atoi(parts[1])
		if e != nil || offset < 0 || offset > len(all) {
			return core.Invalid("INVALID_CURSOR", "invalid capability cursor")
		}
	}
	end := min(offset+limit, len(all))
	next := ""
	if end < len(all) {
		next = cache.ResourceRevision + ":" + strconv.Itoa(end)
	}
	writeJSON(c, 200, map[string]any{"items": all[offset:end], "has_more": end < len(all), "next_cursor": next, "resource_revision": cache.ResourceRevision, "discovered_at": cache.DiscoveredAt, "stale": cache.ResourceRevision != r.RevisionID})
	return nil
}

func (a *api) managedResourceView(ctx context.Context, r core.ControlResource) (map[string]any, error) {
	out := resourceView(r)
	if r.Kind != "skills" {
		return out, nil
	}
	live, e := a.cfg.Current()
	if e != nil {
		return nil, e
	}
	reg, e := skills.NewRegistry(live.Environment.DataRoot)
	if e != nil {
		return nil, e
	}
	var source core.SkillSource
	var body map[string]json.RawMessage
	json.Unmarshal(r.Body, &body)
	delete(body, "id")
	raw, _ := json.Marshal(body)
	json.Unmarshal(raw, &source)
	packages, e := reg.Snapshot(nil, []core.SkillSource{source})
	if e != nil {
		return nil, core.Invalid("INVALID_SKILL", "Skill package could not be prepared")
	}
	if len(packages) == 1 {
		p := packages[0]
		out["name"] = p.Name
		out["description"] = p.Description
		out["content_version"] = p.Version
		out["files"] = p.Files
	}
	return out, nil
}
