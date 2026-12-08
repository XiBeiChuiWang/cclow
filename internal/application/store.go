package application

import (
	"context"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

// Catalog is the management boundary; resources retain immutable historical revisions.
type Catalog interface {
	Authenticate(context.Context, string) (domain.Principal, error)
	NewKey(context.Context, string, string) (string, error)
	RevokeKey(context.Context, string, string) error
	Keys(context.Context, string) ([]string, error)
	GetResource(context.Context, string, string, string, int64) (domain.Resource, error)
	ListResources(context.Context, string, string) ([]domain.Resource, error)
	PutResource(context.Context, domain.Resource, int64) (domain.Resource, error)
	RetireResource(ctx context.Context, tenant, kind, id string, expected int64, actor string) error
	Audit(context.Context, string, string, string, string) error
}
type Runs interface {
	CreateConversation(context.Context, domain.Principal, string, string, string) (domain.Conversation, bool, error)
	GetConversation(context.Context, domain.Principal, string) (domain.Conversation, error)
	ListConversations(context.Context, string, int) ([]domain.Conversation, error)
	Submit(context.Context, domain.Principal, string, domain.Input, string, string, *domain.Origin) (domain.Run, error)
	GetRun(context.Context, domain.Principal, string) (domain.Run, error)
	ListRuns(context.Context, string, int) ([]domain.Run, error)
	ListRunConversations(context.Context, string, RunConversationFilter) ([]RunConversation, error)
	ListConversationRuns(context.Context, string, string, int, int64) ([]RunRecord, error)
	Cancel(context.Context, domain.Principal, string) (domain.Run, error)
	Messages(context.Context, domain.Principal, string, int64, int) ([]domain.Message, error)
	Events(context.Context, domain.Principal, string, int64, int) ([]domain.Event, error)
}
type Work interface {
	ConfigurationVersion(context.Context) (int64, error)
	GrantTool(context.Context, domain.Lease, domain.Run, domain.Event, int64) (domain.Run, error)
	Claim(context.Context, string, time.Duration) (domain.Lease, domain.Run, error)
	Renew(context.Context, domain.Lease, time.Duration) error
	History(context.Context, string, string) ([]domain.Message, domain.Summary, error)
	Step(context.Context, domain.Lease, domain.Run, []domain.Message, []domain.Event, *domain.Summary) (domain.Run, error)
	Resolve(context.Context, string, string, string, domain.Resolution) (domain.Run, error)
}
type Delivery struct {
	ID, Tenant, BindingID, MessageID, Text, Kind, State string
	Attempts                                            int
	LastError                                           string
	ConversationID                                      string                 `json:"-"`
	Artifacts                                           []domain.File          `json:"-"`
	Target                                              *domain.DeliveryTarget `json:"-"`
}
type Inbox struct{ Tenant, BindingID, MessageID, ChatID, Sender, Kind, Text, Payload string }
type Channels interface {
	PutInbox(context.Context, Inbox) (bool, error)
	InboxPending(context.Context, int) ([]Inbox, error)
	CloseInbox(context.Context, Inbox) error
	ChannelConversation(context.Context, Inbox, string, bool) (domain.Conversation, error)
	PutDelivery(context.Context, Delivery) error
	Deliveries(context.Context, int) ([]Delivery, error)
	FinishDelivery(context.Context, string, string, string) error
}
type Store interface {
	Catalog
	Runs
	Work
	Channels
}
