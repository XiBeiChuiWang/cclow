package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

func (a *api) registerResolutions(h *server.Hertz) {
	h.POST("/v1/runs/:run_id/resolutions", a.wrap(a.resolveRun))
	h.GET("/v1/runs/:run_id/resolutions", a.wrap(a.resolutions))
}
func (a *api) resolveRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	expected := string(c.Request.Header.Peek("If-Match"))
	if expected == "" {
		return core.Precondition(true)
	}
	var command core.ResolutionCommand
	if e = body(c, &command); e != nil {
		return e
	}
	op, replayed, e := a.control.Store.ResolveRun(ctx, p, c.Param("run_id"), expected, key, command)
	if e != nil {
		return e
	}
	replay(c, replayed)
	a.runtime.Wake()
	c.Response.Header.Set("Location", "/v1/operations/"+op.ID)
	writeJSON(c, 202, op)
	return nil
}
func (a *api) resolutions(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	if _, e := a.run(ctx, p, c.Param("run_id")); e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	page, e := a.control.Store.ListResolutions(ctx, p, c.Param("run_id"), o)
	if e == nil {
		writeJSON(c, 200, page)
	}
	return e
}
