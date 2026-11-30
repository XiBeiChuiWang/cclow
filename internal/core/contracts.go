package core

import (
	"context"
	"time"
)

type ModelProvider interface {
	Generate(context.Context, ModelRequest, func(Delta)) (ModelResponse, error)
}
type IdentityResolver interface {
	Resolve(context.Context, string) (Principal, error)
}
type Authorizer interface {
	Authorize(context.Context, Principal, string, string) error
}
type Store interface {
	DeliveryStore
	CreateConversation(context.Context, Principal, CreateConversation, string) (Conversation, bool, error)
	GetConversation(context.Context, string, string) (Conversation, error)
	ListConversations(context.Context, string, ListOptions) (Page[Conversation], error)
	SubmitRun(context.Context, Principal, string, CreateRun, string, AgentConfig) (Run, bool, error)
	GetRun(context.Context, string, string) (Run, error)
	ListRuns(context.Context, string, ListOptions) (Page[Run], error)
	RequestCancel(context.Context, Principal, string, string) (Run, bool, error)
	Claim(context.Context, string, time.Duration) (*ClaimedRun, error)
	Renew(context.Context, Lease, time.Duration) (bool, error)
	Admit(context.Context, Lease) ([]Message, error)
	StartAttempt(context.Context, Lease, ModelRequest) (Attempt, error)
	FailAttempt(context.Context, Lease, string, *Error) error
	CommitResponse(context.Context, Lease, Attempt, ModelResponse) error
	CommitToolBatch(context.Context, Lease, Attempt, ModelResponse, []ToolDefinition) error
	PendingTools(context.Context, Lease) ([]ToolInvocation, error)
	AuthorizeToolStart(context.Context, Lease, string) error
	CommitToolResult(context.Context, Lease, string, ToolResult) error
	Finish(context.Context, Lease, string, *Error) error
	Messages(context.Context, string, string, int64, int) ([]Message, error)
	Events(context.Context, string, string, int64, int) (EventPage, error)
	Snapshot(context.Context, string, string, int) (Snapshot, error)
	SubmitCompaction(context.Context, Principal, string, string, string, AgentConfig) (Operation, bool, error)
	GetOperation(context.Context, string, string) (Operation, error)
	ListOperations(context.Context, string, ListOptions) (Page[Operation], error)
	GetCompaction(context.Context, string, string, string) (Compaction, error)
	ListCompactions(context.Context, string, string, ListOptions) (Page[Compaction], error)
	CompleteMaintenance(context.Context, Lease) error
	MarkContextOverflow(context.Context, Lease) error
	ContextState(context.Context, Lease) (ContextState, error)
	CommitCompaction(context.Context, Lease, Compaction, ModelResponse, string) error
	GetArtifact(context.Context, string, string) (Artifact, error)
	ListArtifacts(context.Context, string, ListOptions) (Page[Artifact], error)
	Ping(context.Context) error
}
