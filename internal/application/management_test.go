package application

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"testing"
)

type projectRepository struct{ core.Store }

func (projectRepository) GetResource(_ context.Context, tenant, kind, id string) (core.ControlResource, error) {
	if tenant == "broken" && kind == "tenant" && id == tenant {
		return core.ControlResource{TenantID: tenant, Kind: kind, ID: id}, nil
	}
	return core.ControlResource{}, core.NotFound()
}
func TestAdminCanRepairProjectWithoutResolvingBrokenAgentConfiguration(t *testing.T) {
	service := Management{Store: projectRepository{}, Config: &config.Config{}}
	p, e := service.Project(context.Background(), core.Principal{SubjectType: "admin", SubjectID: "admin"}, "broken")
	if e != nil || p.TenantID != "broken" {
		t.Fatalf("management was coupled to executable Agent configuration: %v %#v", e, p)
	}
}
