package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

func (a *adminAPI) registerManagement(h *server.Hertz) {
	path := "/admin/v1/tenants/:tenant_id/management-jobs"
	h.GET(path, a.wrap(a.managementJobs))
	h.GET(path+"/:job_id", a.wrap(a.managementJobs))
	h.POST(path+"/:job_id/cancellations", a.wrap(a.cancelManagementJob))
	h.POST("/admin/v1/tenants/:tenant_id/cli-installations", a.wrap(a.createCLIInstallation))
}
func (a *adminAPI) managementJobs(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	if id := c.Param("job_id"); id != "" {
		job, e := a.control.Store.GetManagementJob(ctx, p.TenantID, id)
		if e != nil {
			return e
		}
		writeJSON(c, 200, job)
		return nil
	}
	options, e := listOptions(c, p)
	if e != nil {
		return e
	}
	jobs, e := a.control.Store.ListManagementJobs(ctx, p.TenantID, options)
	if e != nil {
		return e
	}
	writeJSON(c, 200, jobs)
	return nil
}
func (a *adminAPI) cancelManagementJob(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	job, dup, e := a.control.Store.CancelManagementJob(ctx, p, c.Param("job_id"), key)
	if e != nil {
		return e
	}
	replay(c, dup)
	managementAccepted(c, job)
	return nil
}
func (a *adminAPI) createCLIInstallation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var request control.CLIInstallationRequest
	if e = body(c, &request); e != nil {
		return e
	}
	job, dup, e := a.control.CreateCLIInstallation(ctx, p, request, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	managementAccepted(c, job)
	return nil
}
func managementAccepted(c *app.RequestContext, j core.ManagementJob) {
	c.Response.Header.Set("Location", "/admin/v1/tenants/"+j.TenantID+"/management-jobs/"+j.ID)
	writeJSON(c, 202, j)
}
