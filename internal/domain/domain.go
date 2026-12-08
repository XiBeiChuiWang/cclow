package domain

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"time"
)

var (
	ErrNotFound             = errors.New("resource not found")
	ErrInvalid              = errors.New("invalid input")
	ErrConflict             = errors.New("conflict")
	ErrLease                = errors.New("lease lost")
	ErrUnauthorized         = errors.New("invalid application credential")
	ErrConfigurationChanged = errors.New("configuration changed before tool dispatch")
)

type Principal struct {
	Tenant string `json:"tenant_id"`
	App    string `json:"application_id"`
	User   string `json:"user_id,omitempty"`

	ProjectUserID string `json:"-"`
	UserIssuer    string `json:"-"`
}

func (p Principal) Subject() string {
	if p.User == "" {
		return "service"
	}
	return "user:" + p.User
}

type Resource struct {
	Tenant  string          `json:"tenant_id"`
	Kind    string          `json:"kind"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Enabled bool            `json:"enabled"`
	Version int64           `json:"version"`
	Data    json.RawMessage `json:"data"`
}

type Ref struct {
	Scope string `json:"scope"`
	ID    string `json:"id"`
}
type Policy struct {
	MaxModelCalls    int `json:"max_model_calls"`
	MaxToolCalls     int `json:"max_tool_calls"`
	MaxSeconds       int `json:"max_seconds"`
	MaxContext       int `json:"max_context"`
	MaxOutput        int `json:"max_output"`
	CompactAtPercent int `json:"compact_at_percent"`
	MaxCompactions   int `json:"max_compactions"`
}
type Binding struct {
	Ref               Ref      `json:"ref"`
	Mode              string   `json:"mode,omitempty"`
	Account           string   `json:"account,omitempty"`
	BackgroundAccount string   `json:"background_account,omitempty"`
	Tools             []string `json:"tools,omitempty"`
}
type Agent struct {
	Prompt       string    `json:"prompt"`
	Model        Ref       `json:"model"`
	SummaryModel *Ref      `json:"summary_model,omitempty"`
	Policy       Policy    `json:"policy"`
	Shell        bool      `json:"shell"`
	Skills       []Ref     `json:"skills,omitempty"`
	CLI          []Binding `json:"cli,omitempty"`
	MCP          []Binding `json:"mcp,omitempty"`
}
type ModelConfig struct {
	Provider      string `json:"provider"`
	Protocol      string `json:"protocol"`
	Endpoint      string `json:"endpoint"`
	Model         string `json:"model"`
	Secret        string `json:"secret_ref"`
	ContextWindow int    `json:"context_window"`
	SupportsImage bool   `json:"supports_image"`
	SupportsPDF   bool   `json:"supports_pdf"`
}
type File struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MIME string `json:"mime"`
	Size int64  `json:"size"`
	Kind string `json:"kind"`
}
type Resolution struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
	Result  string `json:"result,omitempty"`
	Actor   string `json:"actor"`
}

type AppKey struct {
	ID        string    `json:"id"`
	App       string    `json:"application_id"`
	CreatedAt time.Time `json:"created_at"`
}

// WorkspaceInputPath is the read-only tool path for a run attachment.
func (f File) WorkspaceInputPath(runID string) string {
	return path.Join("inputs", runID, f.ID, f.Name)
}

type Attachment struct {
	FileID string `json:"file_id"`
	Mode   string `json:"mode,omitempty"`
}
type Input struct {
	Text        string       `json:"text"`
	Attachments []Attachment `json:"attachments,omitempty"`
}
type Conversation struct {
	ID          string    `json:"conversation_id"`
	Tenant      string    `json:"tenant_id"`
	App         string    `json:"application_id"`
	Subject     string    `json:"-"`
	AgentID     string    `json:"agent_id"`
	ExternalKey string    `json:"external_context_key,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	EventSeq    int64     `json:"-"`
	MessageSeq  int64     `json:"last_message_seq"`
	HeadRunID   string    `json:"head_run_id,omitempty"`
	QueueDepth  int       `json:"queue_depth"`
}
type Origin struct {
	BindingID string `json:"binding_id"`
	MessageID string `json:"message_id"`
	ChatID    string `json:"chat_id,omitempty"`
}
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
	Kind        string          `json:"kind"`
	ResourceID  string          `json:"resource_id,omitempty"`
	Scope       string          `json:"scope,omitempty"`
	Revision    int64           `json:"revision,omitempty"`
	RemoteName  string          `json:"remote_name,omitempty"`
	Mode        string          `json:"mode,omitempty"`
	Account     string          `json:"account,omitempty"`
}
type ToolCall struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Arguments  json.RawMessage `json:"arguments"`
	Definition ToolDefinition  `json:"definition"`
	State      string          `json:"state"`
	Result     string          `json:"result,omitempty"`
}
type Message struct {
	ID          string       `json:"message_id"`
	RunID       string       `json:"run_id"`
	Seq         int64        `json:"seq"`
	Role        string       `json:"role"`
	Text        string       `json:"text"`
	ToolID      string       `json:"tool_id,omitempty"`
	Tools       []ToolCall   `json:"tools,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
}
type Attempt struct {
	ID           string     `json:"attempt_id"`
	AgentVersion int64      `json:"agent_version"`
	ModelVersion int64      `json:"model_version"`
	Model        string     `json:"model"`
	State        string     `json:"state"`
	Purpose      string     `json:"purpose"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}
type Run struct {
	ID               string     `json:"run_id"`
	Tenant           string     `json:"tenant_id"`
	App              string     `json:"-"`
	ConversationID   string     `json:"conversation_id"`
	AgentID          string     `json:"agent_id"`
	Kind             string     `json:"kind"`
	Input            Input      `json:"input"`
	User             string     `json:"-"`
	Status           string     `json:"status"`
	Version          int64      `json:"version"`
	QueueSeq         int64      `json:"queue_seq"`
	CancelRequested  bool       `json:"cancel_requested"`
	CreatedAt        time.Time  `json:"created_at"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	DeadlineAt       *time.Time `json:"deadline_at,omitempty"`
	EndedAt          *time.Time `json:"ended_at,omitempty"`
	PausedAt         *time.Time `json:"paused_at,omitempty"`
	PausedForSeconds int64      `json:"paused_seconds,omitempty"`
	UserMessageID    string     `json:"user_message_id,omitempty"`
	Result           *Message   `json:"result,omitempty"`
	Error            string     `json:"error,omitempty"`
	ErrorCode        string     `json:"error_code,omitempty"`
	Attempts         []Attempt  `json:"model_attempts,omitempty"`
	Tools            []ToolCall `json:"tools,omitempty"`
	Compactions      int        `json:"compactions,omitempty"`
	Files            []File     `json:"files,omitempty"`
	Origin           *Origin    `json:"origin,omitempty"`

	Schedule      *ScheduledRun `json:"schedule,omitempty"`
	ProjectUserID string        `json:"-"`
	UserIssuer    string        `json:"-"`
}

func Terminal(status string) bool {
	return status == "succeeded" || status == "failed" || status == "canceled"
}

type Event struct {
	Seq   int64     `json:"seq"`
	RunID string    `json:"run_id,omitempty"`
	Type  string    `json:"type"`
	Data  any       `json:"data"`
	At    time.Time `json:"created_at"`
}
type Lease struct {
	Tenant, ConversationID, RunID, Owner string
	Epoch                                int64
}
type Summary struct {
	Text    string
	Through int64
}

type DataPart struct {
	MIME, Name string
	Data       []byte
}
type ModelRequest struct {
	Config     ModelConfig
	Credential string
	Prompt     string
	Messages   []Message
	Parts      map[string][]DataPart
	Tools      []ToolDefinition
	MaxOutput  int
}
type ModelResponse struct {
	Text  string
	Calls []ToolCall
}
type Model interface {
	Generate(context.Context, ModelRequest, func(string)) (ModelResponse, error)
}

type CredentialResolver interface {
	Secret(context.Context, string, string) (string, error)
}

type CLIConfig struct {
	Entry       string   `json:"entry"`
	Version     string   `json:"software_version"`
	VersionArgs []string `json:"version_args,omitempty"`
	Skill       *Ref     `json:"skill,omitempty"`
}
type MCPConfig struct {
	Mode     string            `json:"mode"`
	Endpoint string            `json:"endpoint"`
	Command  string            `json:"command"`
	Args     []string          `json:"args"`
	Secret   string            `json:"secret_ref"`
	Headers  map[string]string `json:"headers,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Tools    []ToolDefinition  `json:"tools,omitempty"`
}
type Account struct {
	Provider        string            `json:"provider"`
	Owner           string            `json:"owner"`
	SecretEnv       map[string]string `json:"secret_env"`
	Profile         string            `json:"profile,omitempty"`
	Managed         bool              `json:"managed,omitempty"`
	ExpiresAt       *time.Time        `json:"expires_at,omitempty"`
	FeishuBindingID string            `json:"feishu_binding_id,omitempty"`

	ProjectUserID string              `json:"project_user_id,omitempty"`
	UserIssuer    string              `json:"user_issuer,omitempty"`
	Metadata      *CLIAccountMetadata `json:"authorization_metadata,omitempty"`
	AuthorizedAt  *time.Time          `json:"authorized_at,omitempty"`
}
type SkillConfig struct {
	Text        string             `json:"text"`
	Description string             `json:"description"`
	Bundle      string             `json:"bundle,omitempty"`
	CLIOnly     bool               `json:"cli_only,omitempty"`
	RequiresCLI []Ref              `json:"requires_cli,omitempty"`
	RequiresMCP []Ref              `json:"requires_mcp,omitempty"`
	Source      *GitHubSkillSource `json:"source,omitempty"`
}

type GitHubSkillSource struct {
	Repository string `json:"repository"`
	Ref        string `json:"ref,omitempty"`
	Commit     string `json:"commit"`
	Directory  string `json:"directory,omitempty"`
}

// ToolResultContextBytes is the text budget for projecting one result to the model.
const ToolResultContextBytes = 2048

type ToolResult struct {
	State, Text string
	Files       []File
}

// CLIInput carries a short-lived secret from the trusted account resolver to
// one subprocess through stdin. It is never persisted.
type CLIInput struct {
	Secret    []byte
	ExpiresAt time.Time
}

type Invocation struct {
	Run                    Run
	Call                   ToolCall
	Resource               Resource
	Credential             string
	Env                    map[string]string
	CLIFailedWithoutEffect func([]string, int, []byte) bool `json:"-"`
	CLIArgs                []string
	CLIInput               *CLIInput   `json:"-"`
	CLIResult              *ToolResult `json:"-"`
	InputFiles             []File
}
type Executor interface {
	Execute(context.Context, Invocation) ToolResult
	Inspect(context.Context, Invocation) (ToolResult, bool)
}
