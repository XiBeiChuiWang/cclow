package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type capabilityCatalog struct {
	application.Store
	resources map[[3]string]domain.Resource
}

func (c capabilityCatalog) GetResource(_ context.Context, tenant, kind, id string, _ int64) (domain.Resource, error) {
	resource, ok := c.resources[[3]string{tenant, kind, id}]
	if !ok {
		return resource, domain.ErrNotFound
	}
	return resource, nil
}

func TestWorkerRequiresAnEnabledProject(t *testing.T) {
	w := &Worker{Store: capabilityCatalog{resources: map[[3]string]domain.Resource{
		{"", "tenant", "enabled"}:  {Enabled: true},
		{"", "tenant", "disabled"}: {Enabled: false},
	}}}
	ctx := context.Background()
	if err := w.projectEnabled(ctx, "enabled"); err != nil {
		t.Fatalf("enabled project: %v", err)
	}
	if err := w.projectEnabled(ctx, "disabled"); err == nil {
		t.Fatal("disabled project was accepted")
	}
	if err := w.projectEnabled(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing project error = %v, want not found", err)
	}
}

func TestWorkerRejectsNoncanonicalResourceScope(t *testing.T) {
	w := &Worker{Store: capabilityCatalog{resources: map[[3]string]domain.Resource{
		{"", "model", "same"}:        {Tenant: "", Kind: "model", ID: "same", Enabled: true},
		{"project", "model", "same"}: {Tenant: "project", Kind: "model", ID: "same", Enabled: true},
	}}}
	if resource, err := w.resource(context.Background(), "project", "model", domain.Ref{Scope: "public", ID: "same"}, 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("noncanonical scope resolved to %+v, %v", resource, err)
	}
}

func TestWorkerUsesDiscoveredMCPRemoteName(t *testing.T) {
	w := &Worker{Store: capabilityCatalog{resources: map[[3]string]domain.Resource{
		{"project", "mcp", "catalog"}: {Tenant: "project", ID: "catalog", Enabled: true, Data: json.RawMessage(`{
			"tools": [{"name":"echo","remote_name":"remote-echo"},{"name":"old-echo"}]
		}`)},
	}}}
	r := domain.Run{Tenant: "project"}
	a := domain.Agent{MCP: []domain.Binding{{Ref: domain.Ref{ID: "catalog"}, Tools: []string{"remote-echo"}}}}
	definitions, err := w.definitions(context.Background(), r, a)
	if err != nil || len(definitions) == 0 || definitions[0].RemoteName != "remote-echo" {
		t.Fatalf("discovered remote tool missing from %+v, %v", definitions, err)
	}
	a.MCP[0].Tools = []string{"old-echo"}
	if definitions, err := w.definitions(context.Background(), r, a); err == nil {
		t.Fatalf("tool without a remote name was advertised: %+v", definitions)
	}
}
