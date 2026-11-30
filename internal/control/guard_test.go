package control_test

import (
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
)

func TestGuardDebugSkipsOnlyExternalBinding(t *testing.T) {
	s, err := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	disabled := false
	m, err := control.New(t.Context(), s, &config.Config{Tenants: []config.Tenant{
		{ID: "a", Limits: core.TenantLimits{MaxEnvironmentMemoryMiB: 128}, Bindings: []config.Binding{
			{ID: "api", Kind: "api", AgentID: "agent"},
			{ID: "disabled", Kind: "api", AgentID: "agent", Disabled: true},
		}},
		{ID: "stopped", Enabled: &disabled},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		cfg  core.AgentConfig
		code string
	}{
		{name: "debug has no stored external binding", cfg: core.AgentConfig{TenantID: "a", BindingID: "_debug"}},
		{name: "normal binding remains valid", cfg: core.AgentConfig{TenantID: "a", BindingID: "api"}},
		{name: "missing normal binding remains rejected", cfg: core.AgentConfig{TenantID: "a", BindingID: "missing"}, code: "NOT_FOUND"},
		{name: "disabled normal binding remains rejected", cfg: core.AgentConfig{TenantID: "a", BindingID: "disabled"}, code: "BINDING_DISABLED"},
		{name: "debug respects tenant stop", cfg: core.AgentConfig{TenantID: "stopped", BindingID: "_debug"}, code: "TENANT_DISABLED"},
		{name: "debug respects execution ceiling", cfg: core.AgentConfig{TenantID: "a", BindingID: "_debug", Execution: &core.ExecutionConfig{MemoryMiB: 256}}, code: "ENVIRONMENT_LIMIT"},
		{name: "debug respects MCP ceiling", cfg: core.AgentConfig{TenantID: "a", BindingID: "_debug", MCPServers: []core.MCPServer{{Execution: &core.ExecutionConfig{MemoryMiB: 256}}}}, code: "ENVIRONMENT_LIMIT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := m.Guard(t.Context(), tc.cfg)
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || core.AsError(err).Code != tc.code {
				t.Fatalf("expected %s, got %v", tc.code, err)
			}
		})
	}
}
