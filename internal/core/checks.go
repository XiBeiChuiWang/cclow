package core

import (
	"encoding/json"
	"time"
)

type CheckCommand struct {
	Probe string `json:"probe,omitempty"`
	Query string `json:"query,omitempty"`
}
type CheckJob struct {
	Operation       Operation
	Resource        ControlResource
	Command         CheckCommand
	Config          AgentConfig
	Owner           string
	Epoch           int64
	Attempt         int
	CancelRequested bool
	LeaseUntil      time.Time
}
type CapabilityCache struct {
	TenantID         string          `json:"tenant_id"`
	Kind             string          `json:"kind"`
	ResourceID       string          `json:"resource_id"`
	ResourceRevision string          `json:"resource_revision"`
	DiscoveredAt     time.Time       `json:"discovered_at"`
	Data             json.RawMessage `json:"data"`
}
