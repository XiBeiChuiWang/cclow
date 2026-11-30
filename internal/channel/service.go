// Package channel normalizes verified channel input into the shared durable queue.
package channel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
)

type Envelope struct {
	CredentialContext string                     `json:"-"`
	ActorUserID       string                     `json:"-"` // assigned only after verified ingress
	SourceRequestID   string                     `json:"source_request_id"`
	ConversationKey   string                     `json:"conversation_key"`
	Input             core.Input                 `json:"input"`
	Metadata          map[string]json.RawMessage `json:"metadata,omitempty"`
}
type Service struct {
	secrets core.SecretResolver
	store   core.Store
	cfg     *config.Config
}

func New(store core.Store, cfg *config.Config) *Service { return &Service{store: store, cfg: cfg} }
func key(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
func (s *Service) accept(ctx context.Context, tenant config.Tenant, binding config.Binding, in Envelope, reply *core.FeishuReply, protocolEventID string) (core.Run, bool, error) {
	if in.SourceRequestID == "" || len(in.SourceRequestID) > 256 || in.ConversationKey == "" || len(in.ConversationKey) > 512 {
		return core.Run{}, false, core.Invalid("INVALID_INPUT", "source_request_id and conversation_key are required and bounded")
	}
	if e := in.Input.Validate(); e != nil {
		return core.Run{}, false, e
	}
	raw, _ := json.Marshal(in.Metadata)
	if len(raw) > 16<<10 {
		return core.Run{}, false, core.Invalid("METADATA_TOO_LARGE", "metadata exceeds 16 KiB")
	}
	cfg, e := s.cfg.Resolve(tenant.ID, binding.ID, "")
	if e != nil {
		return core.Run{}, false, e
	}
	p := core.Principal{TenantID: tenant.ID, SubjectType: "application", SubjectID: "channel:" + binding.ID, AllowedAgentIDs: []string{cfg.AgentID}, Access: core.ChannelAccess(binding.ID, in.ConversationKey)}
	if in.ActorUserID != "" {
		actor := in.ActorUserID
		p.UserID = &actor
	}
	conversation, _, e := s.store.CreateConversation(ctx, p, core.CreateConversation{BindingID: binding.ID, AgentID: cfg.AgentID, ExternalContextKey: in.ConversationKey}, key("channel-conversation", binding.ID, in.ConversationKey))
	if e != nil {
		return core.Run{}, false, e
	}
	return s.store.SubmitRun(ctx, p, conversation.ID, core.CreateRun{CredentialContext: in.CredentialContext, ProtocolEventID: protocolEventID, SourceRequestID: in.SourceRequestID, Input: in.Input, Metadata: in.Metadata, Reply: reply, TriggerType: binding.Kind}, key("channel-event", binding.ID, in.SourceRequestID), cfg)
}
func authError() *core.Error {
	return &core.Error{Code: "CHANNEL_AUTH_FAILED", Message: "channel authentication failed", HTTPStatus: 403, Stage: "ingress"}
}

func (s *Service) WithSecrets(resolver core.SecretResolver) *Service { s.secrets = resolver; return s }
