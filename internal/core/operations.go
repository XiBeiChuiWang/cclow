package core

import "time"

type Operation struct {
	ID             string         `json:"id"`
	TenantID       string         `json:"tenant_id"`
	ConversationID string         `json:"conversation_id"`
	AgentID        string         `json:"agent_id"`
	BindingID      string         `json:"binding_id"`
	RunID          string         `json:"run_id"`
	Kind           string         `json:"kind"`
	TargetRef      string         `json:"target_ref"`
	Status         string         `json:"status"`
	Focus          string         `json:"focus,omitempty"`
	InitiatedBy    Principal      `json:"initiated_by"`
	Result         map[string]any `json:"result,omitempty"`
	Error          *Error         `json:"error,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	StartedAt      *time.Time     `json:"started_at,omitempty"`
	FinishedAt     *time.Time     `json:"finished_at,omitempty"`
}
