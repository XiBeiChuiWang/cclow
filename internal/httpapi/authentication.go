package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"strings"
)

func (a *dependencies) credential(ctx context.Context, c *app.RequestContext) (core.Principal, string, error) {
	scheme, key, ok := strings.Cut(string(c.Request.Header.Peek("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || key == "" {
		return core.Principal{}, "", core.Unauthorized()
	}
	if resolver, ok := a.resolver.(core.PurposeIdentityResolver); ok {
		return resolver.ResolveCredential(ctx, key)
	}
	p, e := a.resolver.Resolve(ctx, key)
	return p, core.PurposeAppRuntime, e
}
func (a *runtimeAPI) wrap(fn endpoint) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		p, purpose, e := a.credential(ctx, c)
		if e == nil && (purpose != core.PurposeAppRuntime || p.SubjectType != "application" || p.TenantID == "") {
			e = core.Forbidden()
		}
		if e == nil && p.UserID != nil && (len(*p.UserID) == 0 || len(*p.UserID) > 512 || strings.ContainsAny(*p.UserID, "\x00\r\n")) {
			e = core.Unauthorized()
		}
		if e == nil {
			p.Access = core.ResourceAccess{}
			p.AllowedBindingIDs = nil
			c.Set("credential_purpose", core.PurposeAppRuntime)
			e = fn(ctx, c, p)
		}
		if e != nil {
			problem(c, e)
		}
	}
}
func (a *adminAPI) wrap(fn endpoint) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		p, purpose, e := a.credential(ctx, c)
		if e == nil && (purpose != core.PurposeAdmin || !p.IsAdmin()) {
			e = core.Forbidden()
		}
		if e == nil {
			p.TenantID = ""
			p.UserID = nil
			p.Access = core.ResourceAccess{}
			p.AllowedAgentIDs = nil
			p.AllowedBindingIDs = nil
			if tenant := c.Param("tenant_id"); tenant != "" {
				p, e = a.usecases.Project(ctx, p, tenant)
			}
		}
		if e == nil {
			c.Set("credential_purpose", core.PurposeAdmin)
			e = fn(ctx, c, p)
		}
		if e != nil {
			problem(c, e)
		}
	}
}
