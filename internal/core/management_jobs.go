package core

import (
	"encoding/json"
	"time"
)

// ManagementJob is the public operation plus bounded output. Platform jobs have no tenant.
// Execution inputs and fencing information must never leave the server.
type ManagementJob struct {
	Operation
	Logs            string          `json:"logs"`
	Request         json.RawMessage `json:"-"`
	Owner           string          `json:"-"`
	Epoch           int64           `json:"-"`
	LeaseUntil      time.Time       `json:"-"`
	CancelRequested bool            `json:"-"`
}
