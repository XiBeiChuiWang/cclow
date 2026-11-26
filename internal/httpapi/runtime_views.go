package httpapi

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"time"
)

// Runtime views belong to the C contract. Ownership enforcement and diagnostic
// classification are not part of the application-facing conversation object.
type RuntimeConversationView struct {
	ID                 string                     `json:"id"`
	TenantID           string                     `json:"tenant_id"`
	BindingID          string                     `json:"binding_id"`
	AgentID            string                     `json:"agent_id"`
	ExternalContextKey string                     `json:"external_context_key,omitempty"`
	Title              string                     `json:"title,omitempty"`
	Status             string                     `json:"status"`
	Blocked            bool                       `json:"blocked"`
	Seq                string                     `json:"seq"`
	CreatedBy          core.Principal             `json:"created_by"`
	Metadata           map[string]json.RawMessage `json:"metadata,omitempty"`
	CreatedAt          time.Time                  `json:"created_at"`
	UpdatedAt          time.Time                  `json:"updated_at"`
}
type RuntimeRunView core.Run
type RuntimeArtifactView core.Artifact
type RuntimeFileView struct {
	ID         string         `json:"id"`
	TenantID   string         `json:"tenant_id"`
	Filename   string         `json:"filename"`
	MediaType  string         `json:"media_type"`
	Size       int64          `json:"size"`
	SHA256     string         `json:"sha256"`
	State      string         `json:"state"`
	BindingID  string         `json:"binding_id,omitempty"`
	AgentID    string         `json:"agent_id,omitempty"`
	UploadedBy core.Principal `json:"uploaded_by"`
	CreatedAt  time.Time      `json:"created_at"`
	ExpiresAt  *time.Time     `json:"expires_at,omitempty"`
}

func runtimeConversation(v core.Conversation) RuntimeConversationView {
	return RuntimeConversationView{v.ID, v.TenantID, v.BindingID, v.AgentID, v.ExternalContextKey, v.Title, v.Status, v.Blocked, v.Seq, v.CreatedBy, v.Metadata, v.CreatedAt, v.UpdatedAt}
}
func runtimeFile(v core.InputFile) RuntimeFileView {
	return RuntimeFileView{v.ID, v.TenantID, v.Filename, v.MediaType, v.Size, v.SHA256, v.State, v.BindingID, v.AgentID, v.UploadedBy, v.CreatedAt, v.ExpiresAt}
}
func runtimeSnapshot(v core.Snapshot) any {
	return struct {
		Conversation RuntimeConversationView `json:"conversation"`
		Messages     []core.Message          `json:"messages"`
		PendingRuns  []RuntimeRunView        `json:"pending_runs"`
		UpToSeq      string                  `json:"up_to_seq"`
		LastEventID  string                  `json:"last_event_id"`
	}{runtimeConversation(v.Conversation), v.Messages, mapValues(v.PendingRuns, func(r core.Run) RuntimeRunView { return RuntimeRunView(r) }), v.UpToSeq, v.LastEventID}
}
