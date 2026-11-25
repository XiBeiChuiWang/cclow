package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

type ResolutionCommand struct {
	Action       string      `json:"action"`
	InvocationID string      `json:"invocation_id"`
	Reason       string      `json:"reason"`
	Result       *ToolResult `json:"result,omitempty"`
}
type Resolution struct {
	ID                    string          `json:"id"`
	TenantID              string          `json:"tenant_id"`
	RunID                 string          `json:"run_id"`
	InvocationID          string          `json:"invocation_id"`
	ExecutionAttemptID    string          `json:"execution_attempt_id"`
	NewExecutionAttemptID string          `json:"new_execution_attempt_id,omitempty"`
	Action                string          `json:"action"`
	Reason                string          `json:"reason"`
	InitiatedBy           Principal       `json:"initiated_by"`
	OperationID           string          `json:"operation_id"`
	RunStatus             string          `json:"run_status"`
	Result                *ToolResultView `json:"result,omitempty"`
	CreatedAt             time.Time       `json:"created_at"`
}
type ToolExecutionAttempt struct {
	ID                        string          `json:"id"`
	InvocationID              string          `json:"invocation_id"`
	RunID                     string          `json:"run_id"`
	State                     string          `json:"state"`
	Confirmation              string          `json:"confirmation"`
	StartAuthorized           bool            `json:"start_authorized"`
	AuthorizationResolutionID string          `json:"authorization_resolution_id,omitempty"`
	Result                    *ToolResultView `json:"result,omitempty"`
	CreatedAt                 time.Time       `json:"created_at"`
	UpdatedAt                 time.Time       `json:"updated_at"`
}

func (v ToolInvocation) ExecutionID() string {
	if v.ExecutionAttemptID != "" {
		return v.ExecutionAttemptID
	}
	return v.ID
}
func RunETag(v Run) string {
	raw, _ := json.Marshal(v)
	hash := sha256.Sum256(raw)
	return fmt.Sprintf("\"%x\"", hash)
}
