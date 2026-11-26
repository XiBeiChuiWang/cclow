package application

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func DebugPrincipal(p core.Principal) core.Principal {
	p.Access = core.ResourceAccess{Mode: "admin", Owner: p.SubjectKey(), Source: "_debug", Purpose: "debug"}
	return p
}
func (s *Management) DebugConversation(ctx context.Context, p core.Principal, id string) (core.Conversation, error) {
	c, e := s.Conversation(ctx, p, id)
	if e == nil && (c.Purpose != "debug" || c.BindingID != "_debug" || c.Access.Mode != "admin" || c.Access.Purpose != "debug") {
		return core.Conversation{}, core.NotFound()
	}
	return c, e
}
func (s *Management) DebugConfig(p core.Principal, agent string) (core.AgentConfig, error) {
	if !p.IsAdmin() || agent == "" {
		return core.AgentConfig{}, core.Invalid("AGENT_REQUIRED", "select a saved Agent")
	}
	live, e := s.Config.Current()
	if e != nil {
		return core.AgentConfig{}, e
	}
	clone := *live
	clone.Source = nil
	clone.Tenants = append([]config.Tenant(nil), live.Tenants...)
	for i := range clone.Tenants {
		t := &clone.Tenants[i]
		if t.ID != p.TenantID {
			continue
		}
		t.Bindings = append(append([]config.Binding(nil), t.Bindings...), config.Binding{ID: "_debug", Kind: "api", AgentID: agent})
		return clone.Resolve(p.TenantID, "_debug", agent)
	}
	return core.AgentConfig{}, core.NotFound()
}
func (s *Management) CreateDebugConversation(ctx context.Context, p core.Principal, in core.CreateConversation, key string) (core.Conversation, bool, error) {
	if len(in.Title) > 512 {
		return core.Conversation{}, false, core.Invalid("INVALID_INPUT", "title exceeds 512 bytes")
	}
	cfg, e := s.DebugConfig(p, in.AgentID)
	if e != nil {
		return core.Conversation{}, false, e
	}
	in.BindingID = "_debug"
	in.AgentID = cfg.AgentID
	in.ExternalContextKey = ""
	return s.Store.CreateConversation(ctx, DebugPrincipal(p), in, key)
}
func (s *Management) SubmitDebug(ctx context.Context, p core.Principal, id string, in core.CreateRun, key string) (core.Run, bool, error) {
	c, e := s.DebugConversation(ctx, p, id)
	if e != nil {
		return core.Run{}, false, e
	}
	if len(in.SourceRequestID) == 0 || len(in.SourceRequestID) > 256 {
		return core.Run{}, false, core.Invalid("INVALID_INPUT", "source_request_id (1-256 bytes) required")
	}
	if e = in.Input.Validate(); e != nil {
		return core.Run{}, false, e
	}
	cfg, e := s.DebugConfig(p, c.AgentID)
	if e != nil {
		return core.Run{}, false, e
	}
	cfg.Outputs = nil
	cfg.DefaultOutputID = ""
	cfg.Feishu = nil
	in.TriggerType = "debug"
	in.Reply = nil
	in.ProtocolEventID = ""
	in.AllowTenantFiles = false
	in.DeliveryEndpointID = ""
	return s.Store.SubmitRun(ctx, DebugPrincipal(p), id, in, key, cfg)
}
