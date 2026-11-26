// Package application owns authenticated use cases without depending on an HTTP framework.
package application

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type Runtime struct {
	Store  core.Store
	Config *config.Config
}

func (s *Runtime) Conversation(ctx context.Context, p core.Principal, id string) (core.Conversation, error) {
	v, e := s.Store.GetConversation(ctx, p.TenantID, id)
	if e == nil && !core.CanAccessConversation(p, v) {
		return core.Conversation{}, core.NotFound()
	}
	return v, e
}
func (s *Runtime) Run(ctx context.Context, p core.Principal, id string) (core.Run, error) {
	v, e := s.Store.GetRun(ctx, p.TenantID, id)
	if e != nil {
		return v, e
	}
	if _, e = s.Conversation(ctx, p, v.ConversationID); e != nil {
		return core.Run{}, e
	}
	return v, nil
}

func (s *Runtime) CreateConversation(ctx context.Context, p core.Principal, in core.CreateConversation, key string) (core.Conversation, bool, error) {
	if p.IsAdmin() {
		return core.Conversation{}, false, core.Forbidden()
	}
	if len(in.Title) > 512 || len(in.ExternalContextKey) > 512 {
		return core.Conversation{}, false, core.Invalid("INVALID_INPUT", "title or external context key exceeds 512 bytes")
	}
	cfg, e := s.Config.Resolve(p.TenantID, in.BindingID, in.AgentID)
	if e != nil {
		return core.Conversation{}, false, e
	}
	if cfg.BindingKind != "api" || cfg.BindingID == "_debug" {
		return core.Conversation{}, false, core.Invalid("INVALID_BINDING_KIND", "business conversations require an API binding")
	}
	in.AgentID = cfg.AgentID
	if !p.Allows(in.AgentID, in.BindingID) {
		return core.Conversation{}, false, core.NotFound()
	}
	return s.Store.CreateConversation(ctx, p, in, key)
}
func (s *Runtime) Submit(ctx context.Context, p core.Principal, id string, in core.CreateRun, key string) (core.Run, bool, error) {
	if p.IsAdmin() {
		return core.Run{}, false, core.Forbidden()
	}
	conv, e := s.Conversation(ctx, p, id)
	if e != nil {
		return core.Run{}, false, e
	}
	if len(in.SourceRequestID) == 0 || len(in.SourceRequestID) > 256 {
		return core.Run{}, false, core.Invalid("INVALID_INPUT", "source_request_id (1-256 bytes) is required")
	}
	if e = in.Input.Validate(); e != nil {
		return core.Run{}, false, e
	}
	cfg, e := s.Config.Resolve(p.TenantID, conv.BindingID, conv.AgentID)
	if e != nil {
		return core.Run{}, false, e
	}
	in.TriggerType = "api"
	in.AllowTenantFiles = false
	in.Reply = nil
	in.ProtocolEventID = ""
	return s.Store.SubmitRun(ctx, p, id, in, key, cfg)
}
func (s *Runtime) Cancel(ctx context.Context, p core.Principal, id, key string) (core.Run, bool, error) {
	if p.IsAdmin() {
		return core.Run{}, false, core.Forbidden()
	}
	if _, e := s.Run(ctx, p, id); e != nil {
		return core.Run{}, false, e
	}
	return s.Store.RequestCancel(ctx, p, id, key)
}
