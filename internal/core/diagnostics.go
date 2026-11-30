package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

type ToolResultView struct {
	ExitCode    int      `json:"exit_code"`
	Canceled    bool     `json:"canceled"`
	TimedOut    bool     `json:"timed_out"`
	Truncated   bool     `json:"truncated"`
	TotalBytes  int64    `json:"total_bytes"`
	ErrorCode   string   `json:"error_code,omitempty"`
	ArtifactIDs []string `json:"artifact_refs"`
}
type ToolInvocationView struct {
	Trace                 *ToolTrace             `json:"trace,omitempty"`
	SkillName             string                 `json:"skill_name,omitempty"`
	ExecutionAttemptID    string                 `json:"execution_attempt_id"`
	ExecutionAttempts     []ToolExecutionAttempt `json:"execution_attempts,omitempty"`
	AttemptHistoryLimited bool                   `json:"attempt_history_limited,omitempty"`
	ID                    string                 `json:"id"`
	TenantID              string                 `json:"tenant_id"`
	RunID                 string                 `json:"run_id"`
	ConversationID        string                 `json:"conversation_id"`
	AttemptID             string                 `json:"attempt_id"`
	ToolCallID            string                 `json:"tool_call_id"`
	ToolName              string                 `json:"tool_name"`
	State                 string                 `json:"state"`
	Confirmation          string                 `json:"confirmation"`
	StartAuthorized       bool                   `json:"start_authorized"`
	CreatedAt             time.Time              `json:"created_at"`
	Result                *ToolResultView        `json:"result,omitempty"`
}

func ProjectTool(v ToolInvocation, runStatus string) ToolInvocationView {
	confirmation := "pending"
	if v.State == "completed" {
		confirmation = "confirmed"
		if v.Confirmation != "" {
			confirmation = v.Confirmation
		}
	} else if v.StartAuthorized {
		confirmation = "in_progress"
		if runStatus == "needs_attention" {
			confirmation = "uncertain"
		}
	}
	out := ToolInvocationView{ExecutionAttemptID: v.ExecutionID(), ID: v.ID, TenantID: v.TenantID, RunID: v.RunID, ConversationID: v.ConversationID, AttemptID: v.AttemptID, ToolCallID: v.ToolCall.ID, ToolName: v.ToolCall.Name, State: v.State, Confirmation: confirmation, StartAuthorized: v.StartAuthorized, CreatedAt: v.CreatedAt}
	if v.Result != nil {
		r := v.Result
		out.Result = &ToolResultView{ExitCode: r.ExitCode, Canceled: r.Canceled, TimedOut: r.TimedOut, Truncated: r.Truncated, TotalBytes: r.TotalBytes, ArtifactIDs: r.ArtifactIDs}
		if out.Result.ArtifactIDs == nil {
			out.Result.ArtifactIDs = []string{}
		}
		if r.Error != nil {
			out.Result.ErrorCode = r.Error.Code
		}
	}
	return out
}

// AdminTool adds bounded execution details for workbench runs.
func AdminTool(v ToolInvocation, runStatus string) ToolInvocationView {
	out := ProjectTool(v, runStatus)
	if v.ToolCall.Name == "skill_read" && v.Result != nil && v.Result.ExitCode == 0 && v.Result.Error == nil {
		var data struct {
			Skill string `json:"skill"`
		}
		if json.Unmarshal(v.Result.Data, &data) == nil {
			out.SkillName = data.Skill
		}
	}
	if v.DebugTrace != nil {
		trace := *v.DebugTrace
		if out.SkillName != "" {
			trace.SkillName = out.SkillName
		}
		if r := v.Result; trace.Command != "" && v.StartAuthorized && r != nil {
			const outputLimit = 4096
			trace.Stdout = traceText(r.Stdout, outputLimit)
			trace.Stderr = traceText(r.Stderr, outputLimit)
			trace.OutputLimited = r.Truncated || len(r.Stdout) > outputLimit || len(r.Stderr) > outputLimit
		}
		out.Trace = &trace
	}
	return out
}

type ContextBoundary struct {
	BaseCompactionID string `json:"base_compaction_id,omitempty"`
	FirstMessageSeq  string `json:"first_message_seq,omitempty"`
	LastMessageSeq   string `json:"last_message_seq,omitempty"`
}
type ModelAttemptView struct {
	ReasoningEffort        string `json:"reasoning_effort,omitempty"`
	ReasoningSummary       string `json:"reasoning_summary,omitempty"`
	ReasoningSummaryStatus string `json:"reasoning_summary_status,omitempty"`
	ReasoningTokens        int64  `json:"reasoning_tokens,omitempty"`

	ContextBoundary  *ContextBoundary `json:"context_boundary,omitempty"`
	ID               string           `json:"id"`
	RunID            string           `json:"run_id"`
	MessageID        string           `json:"message_id,omitempty"`
	Number           int              `json:"attempt_number"`
	Status           string           `json:"status"`
	Purpose          string           `json:"purpose"`
	ModelProfileID   string           `json:"model_profile_id"`
	ModelID          string           `json:"model_id"`
	MessageCount     int              `json:"message_count"`
	ToolCount        int              `json:"tool_count"`
	Usage            Usage            `json:"usage"`
	ErrorCode        string           `json:"error_code,omitempty"`
	SecretVersionIDs []string         `json:"secret_version_ids"`
	StartedAt        time.Time        `json:"started_at"`
	FinishedAt       *time.Time       `json:"finished_at,omitempty"`
}
type ToolLog struct {
	ExecutionAttemptID string          `json:"execution_attempt_id,omitempty"`
	Offset             int64           `json:"offset"`
	Timestamp          time.Time       `json:"timestamp"`
	Type               string          `json:"type"`
	Result             *ToolResultView `json:"result,omitempty"`
}
type ToolLogPage struct {
	Items      []ToolLog `json:"items"`
	NextOffset int64     `json:"next_offset"`
	HasMore    bool      `json:"has_more"`
}
type Workspace struct {
	ID             string            `json:"id"`
	TenantID       string            `json:"tenant_id"`
	ConversationID string            `json:"conversation_id"`
	AgentID        string            `json:"agent_id"`
	BindingID      string            `json:"binding_id"`
	ConfigRevision string            `json:"config_revision"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
	Storage        *WorkspaceStorage `json:"storage,omitempty"`
}
type WorkspaceStorage struct {
	State        string `json:"state"`
	FileCount    int64  `json:"file_count"`
	LogicalBytes int64  `json:"logical_bytes"`
	Partial      bool   `json:"partial"`
}

func WorkspaceID(tenant, conversation string) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + conversation))
	return fmt.Sprintf("workspace_%x", sum[:16])
}
