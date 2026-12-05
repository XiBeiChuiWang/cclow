package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type retiredDemoCatalog struct {
	application.Catalog
	retiredProject bool
}

func (s retiredDemoCatalog) GetResource(_ context.Context, tenant, kind, id string, version int64) (domain.Resource, error) {
	if s.retiredProject && kind != "tenant" {
		return domain.Resource{}, fmt.Errorf("seed resolved a resource from a retired project")
	}
	if kind == "agent" && version == 0 {
		return domain.Resource{}, domain.ErrNotFound
	}
	return domain.Resource{Kind: kind, ID: id, Tenant: tenant, Enabled: !(kind == "tenant" && s.retiredProject)}, nil
}

func (retiredDemoCatalog) PutResource(_ context.Context, r domain.Resource, _ int64) (domain.Resource, error) {
	return r, fmt.Errorf("seed attempted to recreate retired resource %s/%s", r.Kind, r.ID)
}

func (retiredDemoCatalog) Authenticate(context.Context, string) (domain.Principal, error) {
	return domain.Principal{Tenant: "demo", App: "demo-app"}, nil
}

func TestSeedDemoRespectsDeletedAgentAndProject(t *testing.T) {
	for _, retiredProject := range []bool{false, true} {
		file := filepath.Join(t.TempDir(), "demo-api-key")
		if err := os.WriteFile(file, []byte("fixture-key"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := seedDemo(context.Background(), retiredDemoCatalog{retiredProject: retiredProject}, file); err != nil {
			t.Fatal(err)
		}
	}
}
