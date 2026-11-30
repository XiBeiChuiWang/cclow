package core

import (
	"context"
	"encoding/json"
	"time"
)

type WebhookEndpoint struct {
	ID            string `json:"id"`
	URL           string `json:"url"`
	SigningKeyID  string `json:"signing_key_id"`
	SigningKeyEnv string `json:"signing_key_env"`
	Disabled      bool   `json:"disabled,omitempty"`
	MaxAttempts   int    `json:"max_attempts,omitempty"`
}
type WebhookIngress struct {
	Keys map[string]string `json:"keys"`
}
type FeishuConfig struct {
	Mode                 string `json:"mode,omitempty"`
	AppID                string `json:"app_id"`
	AppSecretEnv         string `json:"app_secret_env"`
	VerificationTokenEnv string `json:"verification_token_env"`
	EncryptKeyEnv        string `json:"encrypt_key_env,omitempty"`
	TenantKey            string `json:"tenant_key,omitempty"`
	BotOpenID            string `json:"bot_open_id,omitempty"`
	GroupPolicy          string `json:"group_policy,omitempty"`
	APIBase              string `json:"api_base,omitempty"`
	DefaultChatID        string `json:"default_chat_id,omitempty"`
}
type FeishuReply struct {
	ChatID    string `json:"chat_id"`
	MessageID string `json:"message_id,omitempty"`
	ThreadID  string `json:"thread_id,omitempty"`
}
type DeliveryTarget struct {
	Kind    string           `json:"kind"`
	Webhook *WebhookEndpoint `json:"webhook,omitempty"`
	Feishu  *FeishuConfig    `json:"feishu,omitempty"`
	Reply   *FeishuReply     `json:"reply,omitempty"`
}
type Delivery struct {
	ID             string     `json:"id"`
	TenantID       string     `json:"tenant_id"`
	ConversationID string     `json:"conversation_id"`
	RunID          string     `json:"run_id"`
	BindingID      string     `json:"binding_id"`
	AgentID        string     `json:"agent_id"`
	EndpointID     string     `json:"endpoint_id,omitempty"`
	TargetKind     string     `json:"target_kind"`
	TargetSummary  string     `json:"target_summary"`
	EventID        string     `json:"event_id"`
	EventType      string     `json:"event_type"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	Failures       int        `json:"consecutive_failures"`
	Part           int        `json:"next_part"`
	PartCount      int        `json:"part_count"`
	RemoteIDs      []string   `json:"remote_ids,omitempty"`
	Error          *Error     `json:"error,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	NextAttemptAt  *time.Time `json:"next_attempt_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

const (
	FeishuReceivedEvent         = "channel.feishu.received"
	FeishuFeedbackFinishedEvent = "channel.feishu.feedback_finished"
)

func IsFeishuFeedback(event string) bool {
	return event == FeishuReceivedEvent || event == FeishuFeedbackFinishedEvent
}

// FeishuFeedbackState is internal transport state, never model context.
type FeishuFeedbackState struct {
	ReactionID string `json:"reaction_id,omitempty"`
	Uncertain  bool   `json:"uncertain,omitempty"`
}

type FeishuFeedbackStore interface {
	ClaimFeishuFeedback(context.Context, string, time.Duration) (*DeliveryClaim, error)
	CompleteDelivery(context.Context, DeliveryClaim, DeliveryOutcome) error
}

type DeliveryClaim struct {
	Delivery
	Target         DeliveryTarget
	Payload        json.RawMessage
	Text           string
	Owner          string
	Epoch          int64
	AttemptID      string
	FeishuFeedback *FeishuFeedbackState
}
type DeliveryOutcome struct {
	Status         string
	RemoteID       string
	HTTPStatus     int
	Error          *Error
	RetryAfter     time.Duration
	FeishuFeedback *FeishuFeedbackState
}
type DeliveryAttempt struct {
	ID         string     `json:"id"`
	DeliveryID string     `json:"delivery_id"`
	Part       int        `json:"part"`
	Number     int        `json:"number"`
	Status     string     `json:"status"`
	HTTPStatus int        `json:"http_status,omitempty"`
	RemoteID   string     `json:"remote_id,omitempty"`
	Error      *Error     `json:"error,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}
type DeliveryStore interface {
	GetDelivery(context.Context, string, string) (Delivery, error)
	ListDeliveries(context.Context, string, ListOptions) (Page[Delivery], error)
	ListDeliveryAttempts(context.Context, string, string, ListOptions) (Page[DeliveryAttempt], error)
	ClaimDelivery(context.Context, string, time.Duration) (*DeliveryClaim, error)
	CompleteDelivery(context.Context, DeliveryClaim, DeliveryOutcome) error
	Redeliver(context.Context, Principal, string, string) (Operation, bool, error)
}

// ResolveDelivery chooses only configured endpoints or a verified channel origin.
func (c AgentConfig) ResolveDelivery(endpoint string, reply *FeishuReply) (*DeliveryTarget, error) {
	if endpoint == "" && c.BindingKind == "feishu" {
		if c.Feishu == nil {
			return nil, Invalid("INVALID_DELIVERY_TARGET", "Feishu binding lacks configuration")
		}
		if reply == nil && c.Feishu.DefaultChatID != "" {
			reply = &FeishuReply{ChatID: c.Feishu.DefaultChatID}
		}
		if reply == nil || reply.ChatID == "" {
			return nil, Invalid("INVALID_DELIVERY_TARGET", "Feishu reply requires a verified origin or configured default chat")
		}
		return &DeliveryTarget{Kind: "feishu", Feishu: c.Feishu, Reply: reply}, nil
	}
	if reply != nil {
		return nil, Invalid("INVALID_DELIVERY_TARGET", "reply origin is only accepted for a Feishu binding")
	}
	if endpoint == "" {
		endpoint = c.DefaultOutputID
	}
	if endpoint == "" {
		return nil, nil
	}
	for _, e := range c.Outputs {
		if e.ID == endpoint {
			if e.Disabled {
				return nil, Conflict("DELIVERY_TARGET_DISABLED", "output endpoint is disabled")
			}
			copy := e
			return &DeliveryTarget{Kind: "webhook", Webhook: &copy}, nil
		}
	}
	return nil, NotFound()
}
