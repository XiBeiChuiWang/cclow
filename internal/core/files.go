package core

import (
	"context"
	"encoding/json"
	"time"
)

type InputFile struct {
	Access         ResourceAccess `json:"access"`
	ConversationID string         `json:"conversation_id,omitempty"`
	ID             string         `json:"id"`
	TenantID       string         `json:"tenant_id"`
	Filename       string         `json:"filename"`
	MediaType      string         `json:"media_type"`
	Size           int64          `json:"size"`
	SHA256         string         `json:"sha256"`
	State          string         `json:"state"`
	BindingID      string         `json:"binding_id,omitempty"`
	AgentID        string         `json:"agent_id,omitempty"`
	UploadedBy     Principal      `json:"uploaded_by"`
	CreatedAt      time.Time      `json:"created_at"`
	ExpiresAt      *time.Time     `json:"expires_at,omitempty"`
	ContentID      string         `json:"-"`
}
type InputFileRef struct {
	TenantID  string `json:"tenant_id"`
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	ContentID string `json:"content_id"`
}
type ConversationPatch struct {
	Title    *string                     `json:"title,omitempty"`
	Metadata *map[string]json.RawMessage `json:"metadata,omitempty"`
	Status   *string                     `json:"status,omitempty"`
}

type InputFileProvider interface {
	InputFilesForRun(context.Context, Lease) ([]InputFileRef, error)
}
