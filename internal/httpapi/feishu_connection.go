package httpapi

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"time"
)

// feishuConnectionStatus is registered by the host under the existing admin wrapper.
func (a *adminAPI) feishuConnectionStatus(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	resource, e := a.control.Get(ctx, p.TenantID, "channel-bindings", c.Param("resource_id"))
	if e != nil {
		return e
	}
	var binding config.Binding
	if json.Unmarshal(resource.Body, &binding) != nil || binding.Kind != "feishu" || binding.Feishu == nil {
		return core.NotFound()
	}
	mode := binding.Feishu.Mode
	if mode == "" {
		mode = "webhook"
	}
	out := core.FeishuConnectionStatus{TenantID: p.TenantID, BindingID: binding.ID, AppID: binding.Feishu.AppID, Mode: mode, Status: "disconnected", UpdatedAt: time.Now().UTC()}
	disabled := binding.Disabled
	if live, e := a.cfg.Current(); e != nil {
		return e
	} else {
		for _, t := range live.Tenants {
			if t.ID == p.TenantID && t.Enabled != nil && !*t.Enabled {
				disabled = true
			}
		}
	}
	if disabled {
		out.Status = "disabled"
	} else if mode == "webhook" {
		out.Status = "webhook"
	} else {
		stored, e := a.control.Store.FeishuConnectionStatus(ctx, p.TenantID, binding.ID)
		if e == nil && stored.AppID == out.AppID {
			out = stored
		} else if e != nil && core.AsError(e).HTTPStatus != 404 {
			return e
		}
	}
	writeJSON(c, 200, out)
	return nil
}
