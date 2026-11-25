package core

import "encoding/json"

type ProcessTool struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	InputSchema   json.RawMessage `json:"input_schema"`
	OutputSchema  json.RawMessage `json:"output_schema,omitempty"`
	Command       []string        `json:"command"`
	EnvironmentID string          `json:"environment_id"`
}
