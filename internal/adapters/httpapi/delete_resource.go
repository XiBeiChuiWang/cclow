package httpapi

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func (a *API) deleteResource(ctx context.Context, c *app.RequestContext) error {
	var request struct {
		Tenant  string `json:"tenant_id"`
		Kind    string `json:"kind"`
		ID      string `json:"id"`
		Version int64  `json:"version"`
	}
	if !decode(c, &request) {
		return nil
	}
	if !knownKind(request.Kind) || !resourceID.MatchString(request.ID) || request.Version <= 0 ||
		(request.Tenant != "" && !resourceID.MatchString(request.Tenant)) ||
		(request.Kind == "tenant" && request.Tenant != "") {
		return domain.ErrInvalid
	}

	a.resourceMu.Lock()
	defer a.resourceMu.Unlock()
	if err := a.Store.RetireResource(ctx, request.Tenant, request.Kind, request.ID, request.Version, a.auth.user); err != nil {
		return err
	}
	c.SetStatusCode(204)
	return nil
}
