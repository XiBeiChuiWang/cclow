package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"strings"
)

func (a *adminAPI) platformResource(ctx context.Context, c *app.RequestContext, p core.Principal, kind string) error {
	if e := a.management(); e != nil {
		return e
	}
	id, method := c.Param("resource_id"), string(c.Method())
	if method == "GET" {
		if id != "" {
			r, e := a.control.PlatformGet(ctx, kind, id)
			if e != nil {
				return e
			}
			if conditionalRead(c, control.ETag(r)) {
				return nil
			}
			writeJSON(c, 200, resourceView(r))
			return nil
		}
		all, e := a.control.Store.ListPlatformResources(ctx)
		if e != nil {
			return e
		}
		items := []core.ControlResource{}
		for _, r := range all {
			if r.Kind == kind && !r.Retired {
				items = append(items, r)
			}
		}
		return controlPage(c, items)
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	fingerprint := sha256.Sum256(append([]byte(method+"\x00"+string(c.Request.Header.Peek("If-Match"))), c.Request.Body()...))
	var raw []byte
	var expected int64
	if method == "POST" {
		raw, e = rawObject(c)
		if e != nil {
			return e
		}
		var x struct {
			ID string `json:"id"`
		}
		json.Unmarshal(raw, &x)
		id = x.ID
		if id == "" {
			if kind == "skill-groups" {
				return core.Invalid("INVALID_SKILL_GROUP", "a group id is required")
			}
			id = "res_" + hash([]byte("platform:" + kind + ":" + key))[:24]
		}
	}
	// Replay is checked before reading the current revision or applying a merge patch.
	if old, found, e := a.control.Store.LookupPlatformRequest(ctx, p, kind, id, key, fingerprint[:]); e != nil {
		return e
	} else if found {
		replay(c, true)
		c.Response.Header.Set("ETag", control.ETag(old))
		if method == "DELETE" {
			c.SetStatusCode(204)
		} else {
			status := 200
			if method == "POST" {
				status = 201
				c.Response.Header.Set("Location", "/admin/v1/"+kind+"/"+id)
			}
			writeJSON(c, status, resourceView(old))
		}
		return nil
	}
	if method != "POST" {
		expected, e = resourceVersion(c)
		if e != nil {
			return e
		}
		old, e := a.control.PlatformGet(ctx, kind, id)
		if e != nil {
			return e
		}
		raw = old.Body
		if method == "PATCH" {
			if !strings.HasPrefix(strings.ToLower(string(c.Request.Header.ContentType())), "application/merge-patch+json") {
				return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "application/merge-patch+json required", HTTPStatus: 415}
			}
			raw, e = mergePatch(raw, c.Request.Body())
			if e != nil {
				return e
			}
		}
	}
	r, dup, e := a.control.PlatformMutate(ctx, p, kind, id, raw, expected, method == "DELETE", key, fingerprint[:])
	if e != nil {
		return e
	}
	replay(c, dup)
	c.Response.Header.Set("ETag", control.ETag(r))
	if method == "DELETE" {
		c.SetStatusCode(204)
		return nil
	}
	status := 200
	if method == "POST" {
		status = 201
		c.Response.Header.Set("Location", "/admin/v1/"+kind+"/"+id)
	}
	writeJSON(c, status, resourceView(r))
	return nil
}
func (a *adminAPI) availableModels(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	all, e := a.control.AvailableModels(ctx, p.TenantID)
	if e != nil {
		return e
	}
	// Scoped IDs are the cursor identity: public/project names are allowed to coincide.
	records := make([]core.ControlResource, 0, len(all))
	for _, m := range all {
		raw, _ := json.Marshal(m)
		records = append(records, core.ControlResource{ID: m.Scope + ":" + m.ID, Body: raw})
	}
	return controlPage(c, records, func(r core.ControlResource) (map[string]any, error) {
		out := map[string]any{}
		e := json.Unmarshal(r.Body, &out)
		return out, e
	})
}
func (a *adminAPI) checkAvailableModel(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
	op, dup, e := a.control.CreateModelCheck(ctx, p, core.ModelRef{Scope: c.Param("scope"), ID: c.Param("resource_id")}, cmd, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	c.Response.Header.Set("Location", adminPath(p, "/operations/"+op.ID))
	writeJSON(c, 202, op)
	return nil
}
