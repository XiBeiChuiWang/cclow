package core

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type ScheduleTrigger struct {
	Type            string `json:"type"`
	Expression      string `json:"expression,omitempty"`
	IntervalSeconds int64  `json:"interval_seconds,omitempty"`
}
type ConversationPolicy struct {
	Type           string `json:"type,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
}
type ScheduleDefinition struct {
	ID                 string                     `json:"id"`
	Name               string                     `json:"name,omitempty"`
	Trigger            ScheduleTrigger            `json:"trigger"`
	Timezone           string                     `json:"timezone,omitempty"`
	BindingID          string                     `json:"binding_id"`
	AgentID            string                     `json:"agent_id,omitempty"`
	ConversationPolicy ConversationPolicy         `json:"conversation_policy,omitempty"`
	InputTemplate      Input                      `json:"input_template"`
	Metadata           map[string]json.RawMessage `json:"metadata,omitempty"`
	DeliveryEndpointID string                     `json:"delivery_endpoint_id,omitempty"`
	MisfirePolicy      string                     `json:"misfire_policy,omitempty"`
	OverlapPolicy      string                     `json:"overlap_policy,omitempty"`
	Enabled            bool                       `json:"enabled"`
}
type Schedule struct {
	ScheduleDefinition
	TenantID          string        `json:"tenant_id"`
	Version           int64         `json:"version"`
	Generation        int64         `json:"generation"`
	Retired           bool          `json:"retired"`
	NextRunAt         time.Time     `json:"next_run_at"`
	LastFiringID      string        `json:"last_firing_id,omitempty"`
	InitiatedBy       Principal     `json:"initiated_by"`
	CreatedAt         time.Time     `json:"created_at"`
	UpdatedAt         time.Time     `json:"updated_at"`
	Scope             ScheduleScope `json:"-"`
	AllowTenantFiles  bool          `json:"-"`
	MigrationRequired bool          `json:"migration_required,omitempty"`
}
type ScheduleScope struct {
	AllowedAgentIDs   []string `json:"allowed_agent_ids"`
	AllowedBindingIDs []string `json:"allowed_binding_ids"`
}

func (s Schedule) ETag() string { return fmt.Sprintf("\"s%d-g%d\"", s.Version, s.Generation) }
func (s Schedule) Principal() Principal {
	return Principal{TenantID: s.TenantID, SubjectType: "schedule", SubjectID: s.ID, AllowedAgentIDs: []string{s.AgentID}, Access: ResourceAccess{Mode: "schedule", Owner: s.ID, Source: s.BindingID, Purpose: "business"}}
}

type ScheduleFiring struct {
	InitiatedBy     Principal  `json:"initiated_by"`
	ID              string     `json:"id"`
	TenantID        string     `json:"tenant_id"`
	ScheduleID      string     `json:"schedule_id"`
	ScheduleVersion int64      `json:"schedule_version"`
	TriggerType     string     `json:"trigger_type"`
	ScheduledFor    *time.Time `json:"scheduled_for,omitempty"`
	OccurredAt      time.Time  `json:"occurred_at"`
	Status          string     `json:"status"`
	Reason          string     `json:"reason,omitempty"`
	Misfire         bool       `json:"misfire"`
	RunID           string     `json:"run_id,omitempty"`
	ConversationID  string     `json:"conversation_id,omitempty"`
	Error           *Error     `json:"error,omitempty"`
}
type ScheduleConfigResolver func(context.Context, Schedule) (AgentConfig, error)
