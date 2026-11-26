package application

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type Management struct {
	Store  core.Store
	Config *config.Config
}

func (s *Management) Project(ctx context.Context, admin core.Principal, tenant string) (core.Principal, error) {
	if !admin.IsAdmin() {
		return core.Principal{}, core.Forbidden()
	}

	// Management must remain available when an Agent/model graph needs repair.
	repository, ok := s.Store.(interface {
		GetResource(context.Context, string, string, string) (core.ControlResource, error)
	})
	if !ok {
		return core.Principal{}, core.NotFound()
	}
	project, e := repository.GetResource(ctx, tenant, "tenant", tenant)
	if e != nil {
		return core.Principal{}, e
	}
	if project.Retired {
		return core.Principal{}, core.NotFound()
	}
	admin.TenantID = tenant
	return admin, nil
}

func (s *Management) Conversation(ctx context.Context, p core.Principal, id string) (core.Conversation, error) {
	if !p.IsAdmin() || p.TenantID == "" {
		return core.Conversation{}, core.Forbidden()
	}
	return s.Store.GetConversation(ctx, p.TenantID, id)
}
func (s *Management) Run(ctx context.Context, p core.Principal, id string) (core.Run, error) {
	if !p.IsAdmin() || p.TenantID == "" {
		return core.Run{}, core.Forbidden()
	}
	return s.Store.GetRun(ctx, p.TenantID, id)
}

func (s *Management) Cancel(ctx context.Context, p core.Principal, id, key string) (core.Run, bool, error) {
	if _, e := s.Run(ctx, p, id); e != nil {
		return core.Run{}, false, e
	}
	return s.Store.RequestCancel(ctx, p, id, key)
}
