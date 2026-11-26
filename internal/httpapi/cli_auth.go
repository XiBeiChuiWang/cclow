package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"io"
)

func cliAuthBody(c *app.RequestContext, out any) error {
	raw := c.Request.Body()
	if len(raw) > 256<<10 {
		return core.Invalid("REQUEST_TOO_LARGE", "authorization request exceeds 256 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return core.Invalid("INVALID_JSON", "invalid authorization request")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return core.Invalid("INVALID_JSON", "one JSON value required")
	}
	return nil
}
func (a *adminAPI) registerCLIAuth(h *server.Hertz) {
	base := "/admin/v1/tenants/:tenant_id"
	h.GET(base+"/cli-auth-providers", a.wrap(a.cliAuthProviders))
	h.POST(base+"/cli-auth-providers", a.wrap(a.cliAuthProviderCreate))
	h.GET(base+"/cli-connections", a.wrap(a.cliAuthConnections))
	h.POST(base+"/cli-connections", a.wrap(a.cliAuthConnectionCreate))
	h.POST(base+"/cli-connections/:connection_id/revocations", a.wrap(a.cliAuthRevoke))
	h.POST(base+"/cli-connections/:connection_id/jobs", a.wrap(a.cliAuthJob))
	h.POST(base+"/cli-connections/:connection_id/inputs", a.wrap(a.cliAuthInput))
	h.POST(base+"/cli-auth-sessions", a.wrap(a.cliAuthSession))
}
func (a *runtimeAPI) registerCLIAuth(h *server.Hertz) {
	h.GET("/v1/cli-connections", a.wrap(a.cliAuthConnections))
	h.POST("/v1/cli-connections", a.wrap(a.cliAuthConnectionCreate))
	h.POST("/v1/cli-connections/:connection_id/revocations", a.wrap(a.cliAuthRevoke))
	h.POST("/v1/cli-auth-sessions", a.wrap(a.cliAuthUserSession))
}
func (a *dependencies) cliAuthProviders(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	out, e := a.control.Store.ListCLIAuthProviders(ctx, p.TenantID)
	if e == nil {
		writeJSON(c, 200, map[string]any{"items": out, "has_more": false})
	}
	return e
}
func (a *dependencies) cliAuthProviderCreate(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	var in core.CLIAuthProvider
	if e := cliAuthBody(c, &in); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	out, e := a.control.CreateCLIAuthProvider(ctx, p, in, key)
	if e == nil {
		writeJSON(c, 201, out)
	}
	return e
}
func (a *dependencies) cliAuthConnections(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	out, e := a.control.ListCLIConnections(ctx, p)
	if e == nil {
		writeJSON(c, 200, map[string]any{"items": out, "has_more": false})
	}
	return e
}
func (a *dependencies) cliAuthConnectionCreate(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	var in core.CreateCLIConnection
	if e := cliAuthBody(c, &in); e != nil {
		return e
	}
	if !p.IsAdmin() && (in.UserID != "" || in.Mode != "") {
		return core.Invalid("INVALID_CLI_CONNECTION", "runtime authorization ownership is assigned by the credential")
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	out, e := a.control.CreateCLIConnection(ctx, p, in, key)
	if e == nil {
		writeJSON(c, 201, out)
	}
	return e
}
func (a *dependencies) cliAuthRevoke(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	out, e := a.control.RevokeCLIConnection(ctx, p, c.Param("connection_id"), key)
	if e == nil {
		writeJSON(c, 200, out)
	}
	return e
}
func (a *dependencies) cliAuthJob(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	var in struct {
		Action string `json:"action"`
	}
	if e := cliAuthBody(c, &in); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	out, _, e := a.control.CreateCLIAuthJob(ctx, p, c.Param("connection_id"), in.Action, key)
	if e == nil {
		c.Response.Header.Set("Location", "/admin/v1/tenants/"+p.TenantID+"/management-jobs/"+out.ID)
		writeJSON(c, 202, out)
	}
	return e
}
func (a *dependencies) cliAuthInput(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	var in struct {
		Input string `json:"input"`
	}
	if e := cliAuthBody(c, &in); e != nil {
		return e
	}
	if e := a.control.CLIAuthInput(ctx, p, c.Param("connection_id"), in.Input); e != nil {
		return e
	}
	c.SetStatusCode(204)
	return nil
}
func (a *dependencies) cliAuthSession(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	var in struct {
		ConnectionID string `json:"connection_id"`
	}
	if e := cliAuthBody(c, &in); e != nil {
		return e
	}
	out, e := a.control.CreateCLIAuthSession(ctx, p, in.ConnectionID)
	if e == nil {
		writeJSON(c, 201, out)
	}
	return e
}
func (a *dependencies) cliAuthUserSession(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	var in struct {
		ProviderID string `json:"provider_id"`
	}
	if e := cliAuthBody(c, &in); e != nil {
		return e
	}
	out, e := a.control.UserCLIAuthSession(ctx, p, in.ProviderID)
	if e == nil {
		writeJSON(c, 201, out)
	}
	return e
}
func (a *dependencies) registerConnect(h *server.Hertz) {
	h.GET("/connect/v1/sessions/:session_id", func(ctx context.Context, c *app.RequestContext) {
		c.Response.Header.Set("Referrer-Policy", "no-referrer")
		if e := a.management(); e != nil {
			problem(c, e)
			return
		}
		location, e := a.control.BeginCLIAuth(ctx, c.Param("session_id"), c.Query("token"))
		if e != nil {
			problem(c, e)
			return
		}
		c.Redirect(302, []byte(location))
	})
	h.GET("/connect/v1/callback", func(ctx context.Context, c *app.RequestContext) {
		c.Response.Header.Set("Referrer-Policy", "no-referrer")
		c.Response.Header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if e := a.management(); e != nil {
			problem(c, e)
			return
		}
		if e := a.control.CompleteCLIAuth(ctx, c.Query("state"), c.Query("code")); e != nil {
			problem(c, e)
			return
		}
		c.Response.Header.SetContentType("text/html; charset=utf-8")
		c.SetStatusCode(200)
		c.Response.SetBodyString("<!doctype html><html lang=zh-CN><meta charset=utf-8><title>授权完成</title><body><h1>授权完成</h1><p>请返回私聊重试刚才的请求。现在可以关闭此页。</p></body></html>")
	})
}
