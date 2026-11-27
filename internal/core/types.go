// Package core defines transport-independent agent domain contracts.
package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Principal struct {
	Access          ResourceAccess `json:"-"`
	TenantID        string         `json:"tenant_id"`
	SubjectType     string         `json:"subject_type"`
	SubjectID       string         `json:"subject_id"`
	UserID          *string        `json:"user_id,omitempty"`
	AllowedAgentIDs []string       `json:"-"`
}

// AllowsAgent checks credential scope. Binding routing is validated by the
// application/configuration services and is not a credential grant dimension.
func (p Principal) AllowsAgent(agent string) bool {
	return p.AllowedAgentIDs == nil || slices.Contains(p.AllowedAgentIDs, agent)
}

type ModelConfig struct {
	CredentialRef   *SecretRef                 `json:"credential_ref,omitempty"`
	Disabled        bool                       `json:"disabled,omitempty"`
	Description     string                     `json:"description,omitempty"`
	ID              string                     `json:"id"`
	Protocol        string                     `json:"protocol"`
	Endpoint        string                     `json:"endpoint"`
	APIKeyEnv       string                     `json:"api_key_env"`
	ModelID         string                     `json:"model_id"`
	ContextWindow   int                        `json:"context_window,omitempty"`
	MaxOutputTokens int                        `json:"max_output_tokens,omitempty"`
	TimeoutSeconds  int                        `json:"timeout_seconds,omitempty"`
	Parameters      map[string]json.RawMessage `json:"parameters,omitempty"`
}

type AgentConfig struct {
	ModelRef             *ModelRef          `json:"model_ref,omitempty"`
	ModelRevision        string             `json:"model_revision,omitempty"`
	SummaryModelRef      *ModelRef          `json:"summary_model_ref,omitempty"`
	SummaryModelRevision string             `json:"summary_model_revision,omitempty"`
	ProcessTools         []BoundProcessTool `json:"process_tools,omitempty"`
	CLICommands          []CLICommand       `json:"cli_commands,omitempty"`
	InputFiles           []InputFileRef     `json:"input_files,omitempty"`
	BindingKind          string             `json:"binding_kind,omitempty"`
	Feishu               *FeishuConfig      `json:"feishu,omitempty"`
	Outputs              []WebhookEndpoint  `json:"outputs,omitempty"`
	DefaultOutputID      string             `json:"default_output_id,omitempty"`
	MCPServers           []MCPServer        `json:"mcp_servers,omitempty"`
	KnowledgeSources     []KnowledgeSource  `json:"knowledge_sources,omitempty"`
	Context              ContextPolicy      `json:"context,omitempty"`
	SummaryModel         *ModelConfig       `json:"summary_model,omitempty"`
	Skills               []SkillPackage     `json:"skills,omitempty"`
	Execution            *ExecutionConfig   `json:"execution,omitempty"`
	TenantID             string             `json:"tenant_id"`
	AgentID              string             `json:"agent_id"`
	BindingID            string             `json:"binding_id"`
	Version              string             `json:"version"`
	SystemPrompt         string             `json:"system_prompt"`
	Model                ModelConfig        `json:"model"`
	MaxSteps             int                `json:"max_steps"`
	MaxAttempts          int                `json:"max_attempts"`
	MaxRunSeconds        int                `json:"max_run_seconds"`
}

type ContentBlock struct {
	Type   string `json:"type"`
	Text   string `json:"text,omitempty"`
	FileID string `json:"file_id,omitempty"`
}
type Input struct {
	Content []ContentBlock `json:"content"`
}

func (in Input) Text() string {
	var b strings.Builder
	for _, c := range in.Content {
		if c.Type == "file_ref" {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString("[Input file " + c.FileID + "; read-only path inputs/" + c.FileID + " with read_file, or /inputs/" + c.FileID + " in shell]")
		}
		if c.Type == "text" {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

type CreateConversation struct {
	BindingID          string                     `json:"binding_id"`
	AgentID            string                     `json:"agent_id,omitempty"`
	ExternalContextKey string                     `json:"external_context_key,omitempty"`
	Title              string                     `json:"title,omitempty"`
	Metadata           map[string]json.RawMessage `json:"metadata,omitempty"`
}
type CreateRun struct {
	CredentialContext  string                     `json:"-"`
	AllowTenantFiles   bool                       `json:"-"`
	ProtocolEventID    string                     `json:"-"`
	DeliveryEndpointID string                     `json:"delivery_endpoint_id,omitempty"`
	Reply              *FeishuReply               `json:"-"`
	TriggerType        string                     `json:"-"`
	SourceRequestID    string                     `json:"source_request_id"`
	Input              Input                      `json:"input"`
	Metadata           map[string]json.RawMessage `json:"metadata,omitempty"`
}
type Conversation struct {
	Access             ResourceAccess             `json:"access"`
	Purpose            string                     `json:"purpose"`
	ID                 string                     `json:"id"`
	TenantID           string                     `json:"tenant_id"`
	BindingID          string                     `json:"binding_id"`
	AgentID            string                     `json:"agent_id"`
	ExternalContextKey string                     `json:"external_context_key,omitempty"`
	Title              string                     `json:"title,omitempty"`
	Status             string                     `json:"status"`
	Blocked            bool                       `json:"blocked"`
	Seq                string                     `json:"seq"`
	CreatedBy          Principal                  `json:"created_by"`
	Metadata           map[string]json.RawMessage `json:"metadata,omitempty"`
	CreatedAt          time.Time                  `json:"created_at"`
	UpdatedAt          time.Time                  `json:"updated_at"`
}
type Run struct {
	CredentialContext         string                     `json:"credential_context,omitempty"`
	AttentionSince            *time.Time                 `json:"attention_since,omitempty"`
	PausedMilliseconds        int64                      `json:"paused_milliseconds,omitempty"`
	Metadata                  map[string]json.RawMessage `json:"metadata,omitempty"`
	CompactionCount           int                        `json:"compaction_count"`
	SummaryAttemptCount       int                        `json:"summary_attempt_count"`
	ContextOverflowRecoveries int                        `json:"context_overflow_recoveries"`
	ForceContextCompaction    bool                       `json:"-"`
	ID                        string                     `json:"id"`
	TenantID                  string                     `json:"tenant_id"`
	ConversationID            string                     `json:"conversation_id"`
	BindingID                 string                     `json:"binding_id"`
	AgentID                   string                     `json:"agent_id"`
	Status                    string                     `json:"status"`
	Trigger                   string                     `json:"trigger_type"`
	SourceRequestID           string                     `json:"source_request_id"`
	ConfigRevision            string                     `json:"config_revision"`
	InitiatedBy               Principal                  `json:"initiated_by"`
	Input                     Input                      `json:"input"`
	CreatedAt                 time.Time                  `json:"created_at"`
	StartedAt                 *time.Time                 `json:"started_at,omitempty"`
	FinishedAt                *time.Time                 `json:"finished_at,omitempty"`
	ModelStepCount            int                        `json:"model_step_count"`
	StepAttemptCount          int                        `json:"step_attempt_count"`
	AttemptCount              int                        `json:"attempt_count"`
	CancelRequested           bool                       `json:"cancel_requested"`
	FinalMessageIDs           []string                   `json:"final_message_ids"`
	ArtifactIDs               []string                   `json:"artifact_ids"`
	Usage                     Usage                      `json:"usage"`
	Error                     *Error                     `json:"error,omitempty"`
}

func (r Run) Terminal() bool {
	return r.Status == "succeeded" || r.Status == "failed" || r.Status == "canceled"
}

type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
type ToolDefinition struct {
	Route       *ToolRoute      `json:"route,omitempty"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}
type Message struct {
	ID               string          `json:"id"`
	ConversationID   string          `json:"conversation_id"`
	RunID            string          `json:"run_id"`
	Role             string          `json:"role"`
	Content          []ContentBlock  `json:"content"`
	Seq              string          `json:"seq"`
	ToolCalls        []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
	ReasoningContent string          `json:"-"`
	ModelState       json.RawMessage `json:"-"`
	CreatedAt        time.Time       `json:"created_at"`
}
type ModelMessage struct {
	Role             string          `json:"role"`
	Content          string          `json:"content"`
	ReasoningContent string          `json:"reasoning_content,omitempty"`
	ToolCalls        []ToolCall      `json:"tool_calls,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
	ModelState       json.RawMessage `json:"-"`
}
type ModelRequest struct {
	Debug           bool             `json:"debug,omitempty"`
	ContextBoundary *ContextBoundary `json:"context_boundary,omitempty"`
	TenantID        string           `json:"tenant_id,omitempty"`
	Purpose         string           `json:"purpose,omitempty"`
	Config          ModelConfig      `json:"config"`
	Messages        []ModelMessage   `json:"messages"`
	Tools           []ToolDefinition `json:"tools,omitempty"`
}
type Usage struct {
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
	TotalTokens  int64 `json:"total_tokens"`
}
type ModelResponse struct {
	ReasoningSummary string          `json:"reasoning_summary,omitempty"`
	ReasoningTokens  int64           `json:"reasoning_tokens,omitempty"`
	ModelState       json.RawMessage `json:"-"`
	Text             string          `json:"text"`
	Reasoning        string          `json:"reasoning,omitempty"`
	ToolCalls        []ToolCall      `json:"tool_calls,omitempty"`
	FinishReason     string          `json:"finish_reason"`
	Usage            Usage           `json:"usage"`
}
type Delta struct {
	Type           string `json:"type"`
	TenantID       string `json:"-"`
	ConversationID string `json:"conversation_id"`
	RunID          string `json:"run_id"`
	AttemptID      string `json:"attempt_id"`
	MessageID      string `json:"message_id"`
	Index          int    `json:"delta_index"`
	Text           string `json:"text,omitempty"`
}
type Event struct {
	SchemaVersion  int             `json:"schema_version"`
	ID             string          `json:"id"`
	Type           string          `json:"type"`
	TenantID       string          `json:"tenant_id"`
	ConversationID string          `json:"conversation_id"`
	RunID          string          `json:"run_id,omitempty"`
	Seq            string          `json:"seq"`
	OccurredAt     time.Time       `json:"occurred_at"`
	Data           json.RawMessage `json:"data"`
}
type EventPage struct {
	Items            []Event `json:"items"`
	NextAfterEventID string  `json:"next_after_event_id"`
	HasMore          bool    `json:"has_more"`
}
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}
type ListOptions struct {
	Principal            *Principal
	Purpose              string
	ExcludeConfiguration bool
	EndpointID           string
	TargetRef            string
	Kind                 string
	RunID                string
	MediaType            string
	AllowedAgentIDs      []string
	AgentID              string
	ExternalContextKey   string
	Limit                int
	Cursor               string
	ConversationID       string
	Status               string
	BindingID            string
}
type Snapshot struct {
	Conversation Conversation `json:"conversation"`
	Messages     []Message    `json:"messages"`
	PendingRuns  []Run        `json:"pending_runs"`
	UpToSeq      string       `json:"up_to_seq"`
	LastEventID  string       `json:"last_event_id"`
}
type Lease struct {
	TenantID       string
	ConversationID string
	RunID          string
	Owner          string
	Epoch          int64
}
type ClaimedRun struct {
	Run    Run
	Lease  Lease
	Config AgentConfig
}
type Attempt struct {
	ID        string
	Number    int
	MessageID string
}

func NewID(prefix string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure random source unavailable")
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
func EventID(conversationID string, seq int64) string {
	return conversationID + ":" + strconv.FormatInt(seq, 10)
}
func ParseEventID(conversationID, raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	prefix, seq, ok := strings.Cut(raw, ":")
	if !ok || prefix != conversationID || seq == "" {
		return 0, Invalid("INVALID_EVENT_CURSOR", "event cursor belongs to another conversation or is malformed")
	}
	for _, c := range seq {
		if c < '0' || c > '9' {
			return 0, Invalid("INVALID_EVENT_CURSOR", "invalid event sequence")
		}
	}
	n, err := strconv.ParseInt(seq, 10, 64)
	if err != nil || n < 0 {
		return 0, Invalid("INVALID_EVENT_CURSOR", "invalid event sequence")
	}
	return n, nil
}
