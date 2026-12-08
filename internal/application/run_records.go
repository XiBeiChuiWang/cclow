package application

import "time"

type RunRecord struct {
	ID              string    `json:"run_id"`
	Kind            string    `json:"kind"`
	Status          string    `json:"status"`
	CancelRequested bool      `json:"cancel_requested"`
	Preview         string    `json:"preview"`
	CreatedAt       time.Time `json:"created_at"`
}

type RunConversation struct {
	ID              string    `json:"conversation_id"`
	AgentID         string    `json:"agent_id"`
	Type            string    `json:"type"`
	Status          string    `json:"status"`
	CurrentRunID    string    `json:"current_run_id"`
	CancelRequested bool      `json:"cancel_requested"`
	QueueDepth      int       `json:"queue_depth"`
	Latest          RunRecord `json:"latest_run"`
}

type RunConversationFilter struct {
	ID, Status string
	Limit      int
	Offset     int64
}
