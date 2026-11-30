package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

func (a *adminAPI) registerCLIInventory(h *server.Hertz) {
	path := "/admin/v1/tenants/:tenant_id/environments/:resource_id"
	shared := func(refresh bool) app.HandlerFunc {
		return a.wrap(func(ctx context.Context, c *app.RequestContext, _ core.Principal) error {
			if err := a.management(); err != nil {
				return err
			}
			if refresh {
				var input struct{}
				if err := body(c, &input); err != nil {
					return err
				}
			}
			out, err := a.control.SharedCLIInventory(ctx, refresh)
			if err != nil {
				return err
			}
			writeJSON(c, 200, out)
			return nil
		})
	}
	h.GET("/admin/v1/cli-tools", shared(false))
	h.POST("/admin/v1/cli-tools/checks", shared(true))
	h.GET(path+"/cli-tools", a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
		if e := a.management(); e != nil {
			return e
		}
		out, e := a.control.CLIInventory(ctx, p, c.Param("resource_id"))
		if e != nil {
			return e
		}
		writeJSON(c, 200, out)
		return nil
	}))
	h.POST(path+"/cli-checks", a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
		if e := a.management(); e != nil {
			return e
		}
		key, e := commandKey(c)
		if e != nil {
			return e
		}
		var input struct{}
		if e = body(c, &input); e != nil {
			return e
		}
		job, duplicate, e := a.control.CreateCLICheck(ctx, p, c.Param("resource_id"), key)
		if e != nil {
			return e
		}
		replay(c, duplicate)
		c.Response.Header.Set("Location", "/admin/v1/tenants/"+p.TenantID+"/management-jobs/"+job.ID)
		writeJSON(c, 202, job)
		return nil
	}))
	h.GET("/admin/v1/tenants/:tenant_id/skills/:resource_id/dependencies", a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
		if e := a.management(); e != nil {
			return e
		}
		out, e := a.control.SkillDependencies(ctx, p, c.Param("resource_id"), c.Query("environment_id"))
		if e != nil {
			return e
		}
		writeJSON(c, 200, out)
		return nil
	}))
}
