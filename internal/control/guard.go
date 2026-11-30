package control

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

// Guard checks live stops without replacing the Run's pinned definition.
func (m *Manager) Guard(ctx context.Context, cfg core.AgentConfig) error {
	enabled, e := m.Store.TenantEnabled(ctx, cfg.TenantID)
	if e != nil {
		return e
	}
	if !enabled {
		return core.Conflict("TENANT_DISABLED", "tenant no longer accepts execution")
	}
	// _debug is reserved by configuration validation and synthesized only by
	// the admin debug service. It has no persisted external channel binding.
	if cfg.BindingID != "_debug" {
		r, e := m.Store.GetResource(ctx, cfg.TenantID, "channel-bindings", cfg.BindingID)
		if e != nil {
			return e
		}
		var binding struct {
			Disabled bool `json:"disabled"`
		}
		if json.Unmarshal(r.Body, &binding) != nil || r.Retired || binding.Disabled {
			return core.Conflict("BINDING_DISABLED", "channel binding no longer accepts execution")
		}
	}
	limits, e := m.Store.TenantRuntimeLimits(ctx, cfg.TenantID)
	if e != nil {
		return e
	}
	if !limits.AllowsEnvironment(cfg.Execution) {
		return core.Conflict("ENVIRONMENT_LIMIT", "execution exceeds current resource ceiling")
	}
	for _, server := range cfg.MCPServers {
		if !limits.AllowsEnvironment(server.Execution) {
			return core.Conflict("ENVIRONMENT_LIMIT", "MCP execution exceeds current resource ceiling")
		}
	}
	if m.CLIMonitor != nil {
		return m.CLIMonitor.Validate(ctx, cfg)
	}
	return nil
}
