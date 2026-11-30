package core

import "time"

type CLIToolStatus struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Command      []string  `json:"command"`
	ResolvedPath string    `json:"resolved_path,omitempty"`
	Version      string    `json:"software_version,omitempty"`
	Status       string    `json:"status"`
	ErrorCode    string    `json:"error_code,omitempty"`
	Fingerprint  string    `json:"fingerprint,omitempty"`
	FromRoot     bool      `json:"from_root,omitempty"`
	CheckedAt    time.Time `json:"checked_at"`
}
type CLIInventory struct {
	NodeID        string          `json:"node_id"`
	EnvironmentID string          `json:"environment_id"`
	Driver        string          `json:"driver"`
	CLIRoot       string          `json:"cli_root,omitempty"`
	Status        string          `json:"status"`
	ErrorCode     string          `json:"error_code,omitempty"`
	CheckedAt     *time.Time      `json:"checked_at,omitempty"`
	Items         []CLIToolStatus `json:"items"`
}
