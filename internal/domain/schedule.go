package domain

import "time"

type DeliveryTarget struct {
	BindingID       string `json:"binding_id"`
	AppID           string `json:"app_id,omitempty"`
	RecipientType   string `json:"recipient_type"`
	RecipientID     string `json:"recipient_id"`
	NotifyOnFailure bool   `json:"notify_on_failure,omitempty"`
}

type Schedule struct {
	ID           string          `json:"id"`
	Tenant       string          `json:"tenant_id"`
	AgentID      string          `json:"agent_id"`
	Name         string          `json:"name"`
	Instructions string          `json:"instructions"`
	Cron         string          `json:"cron"`
	Timezone     string          `json:"timezone"`
	Enabled      bool            `json:"enabled"`
	Version      int64           `json:"version"`
	NextFireAt   *time.Time      `json:"next_fire_at,omitempty"`
	CreatedBy    string          `json:"created_by,omitempty"`
	AdminCreated bool            `json:"admin_created"`
	Delivery     *DeliveryTarget `json:"delivery,omitempty"`

	PersonalExecution bool                      `json:"personal,omitempty"`
	PauseReason       string                    `json:"pause_reason,omitempty"`
	Personal          *PersonalScheduleIdentity `json:"-"`
	CreatorUserID     string                    `json:"creator_user_id,omitempty"`
}

type ScheduleFiring struct {
	ID            string    `json:"id"`
	ScheduleID    string    `json:"schedule_id"`
	ScheduledAt   time.Time `json:"scheduled_at"`
	Trigger       string    `json:"trigger"`
	Status        string    `json:"status"`
	Reason        string    `json:"reason,omitempty"`
	RunID         string    `json:"run_id,omitempty"`
	RunStatus     string    `json:"run_status,omitempty"`
	DeliveryID    string    `json:"delivery_id,omitempty"`
	DeliveryState string    `json:"delivery_state,omitempty"`
}

// ScheduledRun carries the planned time and the destination captured at dispatch.
type ScheduledRun struct {
	ScheduleID   string          `json:"schedule_id"`
	FiringID     string          `json:"firing_id"`
	ScheduledAt  time.Time       `json:"scheduled_at"`
	Timezone     string          `json:"timezone"`
	Delivery     *DeliveryTarget `json:"delivery,omitempty"`
	AdminCreated bool            `json:"admin_created,omitempty"`

	Personal *PersonalScheduleIdentity `json:"-"`
}
