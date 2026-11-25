package httpapi

import (
	"context"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
)

func (a *api) submitCompaction(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in struct {
		Focus string `json:"focus,omitempty"`
	}
	if e = body(c, &in); e != nil {
		return e
	}
	conversation, e := a.conversation(ctx, p, c.Param("conversation_id"))
	if e != nil {
		return e
	}
	cfg, e := a.cfg.Resolve(p.TenantID, conversation.BindingID, conversation.AgentID)
	if e != nil {
		return e
	}
	v, dup, e := a.store.SubmitCompaction(ctx, p, conversation.ID, in.Focus, key, cfg)
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	c.Response.Header.Set("Location", "/v1/operations/"+v.ID)
	writeJSON(c, 202, v)
	return nil
}
func (a *api) listCompactions(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	v, e := a.store.ListCompactions(ctx, p.TenantID, id, o)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}
func (a *api) getCompaction(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	v, e := a.store.GetCompaction(ctx, p.TenantID, id, c.Param("compaction_id"))
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}
func (a *api) operation(ctx context.Context, p core.Principal, id string) (core.Operation, error) {
	v, e := a.store.GetOperation(ctx, p.TenantID, id)
	if e == nil && !p.Allows(v.AgentID, v.BindingID) {
		e = core.NotFound()
	}
	return v, e
}
func (a *api) getOperation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.operation(ctx, p, c.Param("operation_id"))
	if e == nil && (v.Kind == "resource_check" || v.Kind == "skill_refresh") && !configurationOperationAllowed(c, p) {
		return core.NotFound()
	}
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, v)
	}
	return nil
}
func (a *api) listOperations(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	if target := c.Query("target_ref"); target != "" {
		o.TargetRef = target
	}
	o.Kind = c.Query("kind")
	o.ExcludeConfiguration = !configurationOperationAllowed(c, p)
	if o.ConversationID != "" {
		if _, e = a.conversation(ctx, p, o.ConversationID); e != nil {
			return e
		}
	}
	v, e := a.store.ListOperations(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}
func (a *api) cancelOperation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if len(c.Request.Body()) > 0 {
		if e = body(c, &struct{}{}); e != nil {
			return e
		}
	}
	v, e := a.operation(ctx, p, c.Param("operation_id"))
	if e == nil && (v.Kind == "resource_check" || v.Kind == "skill_refresh") && !configurationOperationAllowed(c, p) {
		return core.NotFound()
	}
	if e != nil {
		return e
	}
	if v.Kind == "resource_check" || v.Kind == "skill_refresh" {
		if e := a.management(); e != nil {
			return e
		}
		v, dup, e := a.control.Store.CancelCheck(ctx, p, v.ID, key)
		if e != nil {
			return e
		}
		replay(c, dup)
		writeJSON(c, 202, v)
		return nil
	}
	if v.Kind != "compaction" {
		return core.Conflict("OPERATION_NOT_CANCELLABLE", "operation does not support cancellation")
	}
	_, dup, e := a.store.RequestCancel(ctx, p, v.RunID, hash([]byte(v.ID+"\x00"+key)))
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	v, e = a.operation(ctx, p, v.ID)
	if e == nil {
		writeJSON(c, 202, v)
	}
	return e
}

func configurationOperationAllowed(c *app.RequestContext, p core.Principal) bool {
	purpose, _ := c.Get("credential_purpose")
	return purpose == core.PurposeTenantConfig && p.AllowedAgentIDs == nil && p.AllowedBindingIDs == nil
}
