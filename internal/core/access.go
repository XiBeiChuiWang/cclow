package core

import (
	"encoding/json"
	"strings"
)

// ResourceAccess is assigned by trusted application services, never by request metadata.
// It identifies ownership; it does not grant a caller access to an arbitrary resource.
type ResourceAccess struct {
	Mode    string `json:"mode"`
	Owner   string `json:"owner"`
	Source  string `json:"source,omitempty"`
	Purpose string `json:"purpose"`
}

// SubjectKey preserves historical service-key idempotency across key rotation.
// User calls use a structured identity so two end users cannot share request caches.
func (p Principal) SubjectKey() string {
	if p.UserID == nil {
		return p.SubjectType + ":" + p.SubjectID
	}
	raw, _ := json.Marshal([]string{"user-v1", p.SubjectType, p.SubjectID, *p.UserID})
	return string(raw)
}

// Scope returns the caller's trusted resource namespace. Transport adapters must
// clear any incoming scope on ordinary application credentials.
func (p Principal) Scope() ResourceAccess {
	if p.Access.Mode != "" {
		return p.Access
	}
	if p.IsAdmin() {
		return ResourceAccess{Mode: "admin", Owner: p.SubjectKey(), Purpose: "business"}
	}
	if p.UserID != nil {
		return ResourceAccess{Mode: "user", Owner: *p.UserID, Purpose: "business"}
	}
	raw, _ := json.Marshal([]string{p.SubjectType, p.SubjectID})
	return ResourceAccess{Mode: "application", Owner: string(raw), Purpose: "business"}
}
func (p Principal) IsAdmin() bool { return p.SubjectType == "admin" || p.SubjectType == "platform" }
func (p Principal) CanAccess(access ResourceAccess) bool {
	if p.IsAdmin() {
		return true
	}
	own := p.Scope()
	return access.Mode != "" && access.Mode == own.Mode && access.Owner == own.Owner && access.Purpose == own.Purpose && (access.Mode != "channel" || access.Source == own.Source)
}
func ConversationAccess(c Conversation) ResourceAccess {
	if c.Access.Mode != "" {
		return c.Access
	}
	if c.CreatedBy.SubjectID != "" && c.CreatedBy.SubjectType == "application" && !strings.HasPrefix(c.CreatedBy.SubjectID, "channel:") {
		return c.CreatedBy.Scope()
	}
	return ResourceAccess{Mode: "admin", Owner: "unresolved:" + c.ID, Purpose: "business"}
}
func CanAccessConversation(p Principal, c Conversation) bool {
	return p.TenantID == c.TenantID && p.Allows(c.AgentID, c.BindingID) && p.CanAccess(ConversationAccess(c))
}
func ChannelAccess(binding, external string) ResourceAccess {
	raw, _ := json.Marshal([]string{binding, external})
	return ResourceAccess{Mode: "channel", Owner: string(raw), Source: binding, Purpose: "business"}
}
