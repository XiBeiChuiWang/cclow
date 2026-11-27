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
type BoundProcessTool struct {
	Tool      ProcessTool     `json:"tool"`
	Execution ExecutionConfig `json:"execution"`
}
type ProcessRequest struct {
	Command []string        `json:"command"`
	Input   json.RawMessage `json:"input"`
}
type CLICommand struct {
	FromRoot        bool     `json:"from_root,omitempty"`
	Name            string   `json:"name,omitempty"`
	VersionArgs     []string `json:"version_args,omitempty"`
	Constraints     []string `json:"version_requirements,omitempty"`
	RequiredBy      []string `json:"required_by,omitempty"`
	DependencyError string   `json:"dependency_error,omitempty"`
	Fingerprint     string   `json:"fingerprint,omitempty"`
	SoftwareVersion string   `json:"software_version,omitempty"`
	ID              string   `json:"id"`
	Command         []string `json:"command"`
}
