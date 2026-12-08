package httpapi

import (
	"context"
	"errors"

	"github.com/cloudwego/hertz/pkg/app"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func (a *API) listProjectUsers(ctx context.Context, c *app.RequestContext) error {
	tenant := c.Query("tenant_id")
	if !resourceID.MatchString(tenant) {
		return domain.ErrInvalid
	}
	if a.Users == nil {
		return errors.New("user directory unavailable")
	}
	items, err := a.Users.Repository.ListProjectUsers(ctx, tenant)
	if err != nil {
		return err
	}
	if contacts, ok := a.Feishu.(interface {
		EnrichProjectUserNames(context.Context, string, []domain.ProjectUser)
	}); ok {
		contacts.EnrichProjectUserNames(ctx, tenant, items)
	}
	c.JSON(200, map[string]any{"items": items})
	return nil
}

func (a *API) setProjectUserStatus(ctx context.Context, c *app.RequestContext) error {
	tenant, id := c.Query("tenant_id"), c.Param("id")
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if !decode(c, &input) {
		return nil
	}
	if input.Enabled == nil || !resourceID.MatchString(tenant) || !resourceID.MatchString(id) {
		return domain.ErrInvalid
	}
	if a.Users == nil {
		return errors.New("user directory unavailable")
	}
	user, err := a.Users.Repository.SetProjectUserEnabled(ctx, tenant, id, *input.Enabled)
	if err != nil {
		return err
	}
	action := "user.disable"
	if user.Enabled {
		action = "user.enable"
	}
	_ = a.Store.Audit(ctx, a.auth.user, tenant, action, id)
	c.JSON(200, user)
	return nil
}

func (a *API) listUserAuthorizations(ctx context.Context, c *app.RequestContext) error {
	tenant, id := c.Query("tenant_id"), c.Param("id")
	if !resourceID.MatchString(tenant) || !resourceID.MatchString(id) {
		return domain.ErrInvalid
	}
	items, err := a.CLIAccounts.ListUserAuthorizations(ctx, tenant, id)
	if err != nil {
		return err
	}
	c.JSON(200, map[string]any{"items": items})
	return nil
}

func (a *API) revokeUserAuthorization(ctx context.Context, c *app.RequestContext) error {
	tenant, id, account := c.Query("tenant_id"), c.Param("id"), c.Param("account_id")
	if !resourceID.MatchString(tenant) || !resourceID.MatchString(id) || !resourceID.MatchString(account) {
		return domain.ErrInvalid
	}
	if err := a.CLIAccounts.RevokeUserAuthorization(ctx, tenant, id, account, a.auth.user); err != nil {
		return err
	}
	c.SetStatusCode(204)
	return nil
}
