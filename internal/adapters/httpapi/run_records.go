package httpapi

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func (a *API) adminRunConversations(ctx context.Context, c *app.RequestContext) error {
	tenant := c.Query("tenant_id")
	limit, err := pageSize(c, 100)
	if err != nil || !resourceID.MatchString(tenant) {
		return domain.ErrInvalid
	}
	offset, err := number(c.Query("offset"), 0)
	if err != nil {
		return err
	}
	status := c.Query("status")
	switch status {
	case "", "queued", "running", "needs_attention", "succeeded", "failed", "canceled":
	default:
		return domain.ErrInvalid
	}
	rows, err := a.Store.ListRunConversations(ctx, tenant, application.RunConversationFilter{
		Status: status, Limit: limit + 1, Offset: offset,
	})
	if err != nil {
		return err
	}
	runRecordPage(c, rows, limit)
	return nil
}

func (a *API) adminRunConversation(ctx context.Context, c *app.RequestContext) error {
	tenant, id := c.Query("tenant_id"), c.Param("id")
	if !resourceID.MatchString(tenant) || !resourceID.MatchString(id) {
		return domain.ErrInvalid
	}
	rows, err := a.Store.ListRunConversations(ctx, tenant, application.RunConversationFilter{ID: id, Limit: 1})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return domain.ErrNotFound
	}
	c.JSON(200, rows[0])
	return nil
}

func (a *API) adminRunConversationMessages(ctx context.Context, c *app.RequestContext) error {
	tenant := c.Query("tenant_id")
	if !resourceID.MatchString(tenant) || !resourceID.MatchString(c.Param("id")) {
		return domain.ErrInvalid
	}
	return a.messages(ctx, c, domain.Principal{Tenant: tenant})
}

func (a *API) adminRunConversationRuns(ctx context.Context, c *app.RequestContext) error {
	tenant, id := c.Query("tenant_id"), c.Param("id")
	limit, err := pageSize(c, 100)
	if err != nil || !resourceID.MatchString(tenant) || !resourceID.MatchString(id) {
		return domain.ErrInvalid
	}
	offset, err := number(c.Query("offset"), 0)
	if err != nil {
		return err
	}
	if _, err := a.Store.GetConversation(ctx, domain.Principal{Tenant: tenant}, id); err != nil {
		return err
	}
	rows, err := a.Store.ListConversationRuns(ctx, tenant, id, limit+1, offset)
	if err != nil {
		return err
	}
	runRecordPage(c, rows, limit)
	return nil
}

func runRecordPage[T any](c *app.RequestContext, rows []T, limit int) {
	c.JSON(200, map[string]any{"items": rows[:min(len(rows), limit)], "has_more": len(rows) > limit})
}
