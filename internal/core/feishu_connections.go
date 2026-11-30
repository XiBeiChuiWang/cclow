package core

import "time"

type FeishuConnectionStatus struct {
	TenantID    string     `json:"tenant_id"`
	BindingID   string     `json:"binding_id"`
	AppID       string     `json:"app_id"`
	Mode        string     `json:"mode"`
	Status      string     `json:"status"`
	UpdatedAt   time.Time  `json:"updated_at,omitempty"`
	LastEventAt *time.Time `json:"last_event_at,omitempty"`
	ErrorCode   string     `json:"error_code,omitempty"`
}
type FeishuConnectionLease struct {
	TenantID, BindingID, AppID, Owner string
	Epoch                             int64
	Until                             time.Time
}
