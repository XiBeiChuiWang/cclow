package core

import (
	"context"
	"encoding/json"
	"time"
)

type SourceReference struct {
	SourceID   string `json:"source_id,omitempty"`
	DocumentID string `json:"document_id,omitempty"`
	Title      string `json:"title,omitempty"`
	URL        string `json:"url"`
}
type ToolResult struct {
	WorkspaceChanges *WorkspaceChanges `json:"-"`
	Sources          []SourceReference `json:"sources,omitempty"`
	Artifacts        []Artifact        `json:"-"`
	Stdout           string            `json:"stdout"`
	Stderr           string            `json:"stderr"`
	ExitCode         int               `json:"exit_code"`
	TimedOut         bool              `json:"timed_out"`
	Canceled         bool              `json:"canceled"`
	Truncated        bool              `json:"truncated"`
	TotalBytes       int64             `json:"total_bytes"`
	ArtifactIDs      []string          `json:"artifact_refs,omitempty"`
	Data             json.RawMessage   `json:"data,omitempty"`
	Error            *Error            `json:"error,omitempty"`
}
type ToolInvocation struct {
	DebugTrace                *ToolTrace     `json:"debug_trace,omitempty"`
	ExecutionAttemptID        string         `json:"execution_attempt_id,omitempty"`
	ExecutionCreatedAt        *time.Time     `json:"execution_created_at,omitempty"`
	AuthorizationResolutionID string         `json:"authorization_resolution_id,omitempty"`
	Confirmation              string         `json:"confirmation,omitempty"`
	Definition                ToolDefinition `json:"definition"`
	ID                        string         `json:"id"`
	TenantID                  string         `json:"tenant_id"`
	ConversationID            string         `json:"conversation_id"`
	RunID                     string         `json:"run_id"`
	AttemptID                 string         `json:"attempt_id"`
	ToolCall                  ToolCall       `json:"tool_call"`
	Position                  int            `json:"position"`
	State                     string         `json:"state"`
	StartAuthorized           bool           `json:"start_authorized"`
	Result                    *ToolResult    `json:"result,omitempty"`
	CreatedAt                 time.Time      `json:"created_at"`
}
type ToolExecutor interface {
	Definitions(AgentConfig) []ToolDefinition
	Prepare(context.Context, ToolInvocation, AgentConfig) error
	Execute(context.Context, ToolInvocation, AgentConfig) (ToolResult, error)
	Cancel(context.Context, ToolInvocation, AgentConfig) (ToolResult, error)
}

type ExecutionConfig struct {
	CLIRoot        string            `json:"cli_root,omitempty"`
	CLIAuth        []CLIAuthBinding  `json:"cli_auth,omitempty"`
	Driver         string            `json:"driver,omitempty"`
	Image          string            `json:"image,omitempty"`
	Network        string            `json:"network,omitempty"`
	UID            int               `json:"uid,omitempty"`
	GID            int               `json:"gid,omitempty"`
	MemoryMiB      int64             `json:"memory_mib,omitempty"`
	CPUMillis      int64             `json:"cpu_millis,omitempty"`
	PIDs           int64             `json:"pids,omitempty"`
	TimeoutSeconds int               `json:"timeout_seconds,omitempty"`
	CLIEnv         map[string]string `json:"cli_env_refs,omitempty"`
	CLIMounts      map[string]string `json:"cli_mounts,omitempty"`
}

// ExecutionDriver preserves the meaning of configurations pinned before drivers existed.
func ExecutionDriver(x *ExecutionConfig) string {
	if x == nil || x.Driver == "" {
		return "docker"
	}
	return x.Driver
}
