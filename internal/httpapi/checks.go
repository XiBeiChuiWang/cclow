package httpapi

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"strconv"
	"strings"
)

func (a *adminAPI) cachedTools(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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

func (a *adminAPI) managedResourceView(ctx context.Context, r core.ControlResource) (map[string]any, error) {
	out := resourceView(r)
	if r.Kind != "skills" {
		return out, nil
	}
	p, e := a.control.SkillPackage(ctx, r)
	if e != nil {
		return nil, e
	}
	out["name"] = p.Name
	out["description"] = p.Description
	out["content_version"] = p.Version
	out["files"] = p.Files
	return out, nil
}
