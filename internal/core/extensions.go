package core

import "context"

// Only secret references are stored in a Run's immutable configuration.
type MCPServer struct {
	ID             string           `json:"id"`
	Transport      string           `json:"transport"`
	Endpoint       string           `json:"endpoint,omitempty"`
	BearerTokenEnv string           `json:"bearer_token_env,omitempty"`
	Command        []string         `json:"command,omitempty"`
	Execution      *ExecutionConfig `json:"execution,omitempty"`
	AllowedTools   []string         `json:"allowed_tools,omitempty"`
	ResourceURIs   []string         `json:"resource_uris,omitempty"`
	PromptNames    []string         `json:"prompt_names,omitempty"`
	TimeoutSeconds int              `json:"timeout_seconds,omitempty"`
}
type KnowledgeSource struct {
	ID             string   `json:"id"`
	Endpoint       string   `json:"endpoint"`
	APIKeyEnv      string   `json:"api_key_env,omitempty"`
	SourceIDs      []string `json:"source_ids"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	TopK           int      `json:"top_k,omitempty"`
}
type ToolRoute struct {
	Adapter  string `json:"adapter"`
	ServerID string `json:"server_id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Version  string `json:"version"`
}

// ToolCatalog can discover declarations using a scoped connection before a step.
// The resulting declarations must remain frozen for retries of that step.
type ToolCatalog interface {
	ResolveDefinitions(context.Context, AgentConfig, string) ([]ToolDefinition, error)
}
type ToolNamespace interface{ Owns(string) bool }

func ResolveTools(ctx context.Context, e ToolExecutor, cfg AgentConfig, conversation string) ([]ToolDefinition, error) {
	if c, ok := e.(ToolCatalog); ok {
		return c.ResolveDefinitions(ctx, cfg, conversation)
	}
	return e.Definitions(cfg), nil
}
