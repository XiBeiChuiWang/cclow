package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
)

func (a *api) delivery(ctx context.Context, p core.Principal, id string) (core.Delivery, error) {
	v, e := a.store.GetDelivery(ctx, p.TenantID, id)
	if e == nil && !p.Allows(v.AgentID, v.BindingID) {
		e = core.NotFound()
	}
	return v, e
}
func (a *api) listDeliveries(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	o.RunID = c.Query("run_id")
	o.EndpointID = c.Query("endpoint_id")
	v, e := a.store.ListDeliveries(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}
func (a *api) getDelivery(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.delivery(ctx, p, c.Param("delivery_id"))
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, v)
	}
	return nil
}
func (a *api) deliveryAttempts(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.delivery(ctx, p, c.Param("delivery_id"))
	if e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	page, e := a.store.ListDeliveryAttempts(ctx, p.TenantID, v.ID, o)
	if e == nil {
		writeJSON(c, 200, page)
	}
	return e
}
func (a *api) redeliver(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if len(c.Request.Body()) > 0 {
		if e = body(c, &struct{}{}); e != nil {
			return e
		}
	}
	v, e := a.delivery(ctx, p, c.Param("delivery_id"))
	if e != nil {
		return e
	}
	op, dup, e := a.store.Redeliver(ctx, p, v.ID, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	c.Response.Header.Set("Location", "/v1/operations/"+op.ID)
	writeJSON(c, 202, op)
	return nil
}
