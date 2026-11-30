package core

import (
	"context"
	"io"
	"time"
)

type Artifact struct {
	ExecutionAttemptID string    `json:"execution_attempt_id,omitempty"`
	ID                 string    `json:"id"`
	TenantID           string    `json:"tenant_id"`
	ConversationID     string    `json:"conversation_id"`
	RunID              string    `json:"run_id"`
	InvocationID       string    `json:"invocation_id"`
	AgentID            string    `json:"agent_id"`
	BindingID          string    `json:"binding_id"`
	Filename           string    `json:"filename"`
	MediaType          string    `json:"media_type"`
	Size               int64     `json:"size"`
	SHA256             string    `json:"sha256"`
	Kind               string    `json:"kind"`
	CreatedAt          time.Time `json:"created_at"`
}
type ReadSeekCloser interface {
	io.Reader
	io.Seeker
	io.Closer
}
type ArtifactStore interface {
	Put(context.Context, Artifact, io.Reader) (Artifact, error)
	Open(context.Context, string) (ReadSeekCloser, error)
}
