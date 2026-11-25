package core

import (
	"context"
	"encoding/json"
	"time"
)

const (
	PurposePlatform     = "platform"
	PurposeTenantConfig = "tenant_config"
	PurposeAppRuntime   = "app_runtime"
)

type PurposeIdentityResolver interface {
	ResolveCredential(context.Context, string) (Principal, string, error)
}
type SecretValue struct {
	Value   string
	Version string
}
type SecretResolver interface {
	ResolveSecret(context.Context, string, string, string) (SecretValue, error)
}
type ControlResource struct {
	TenantID   string          `json:"tenant_id"`
	Kind       string          `json:"resource_kind"`
	ID         string          `json:"id"`
	RevisionID string          `json:"revision_id"`
	Version    int64           `json:"version"`
	Body       json.RawMessage `json:"configuration"`
	Retired    bool            `json:"retired"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}
type ResourceMutation struct {
	Kind, ID, Key   string
	Body            json.RawMessage
	Private         []byte
	ExpectedVersion int64
	Retired         bool
	RequestHash     []byte
	Validate        func(context.Context, []ControlResource) error
}
type AccessCredential struct {
	ID                string     `json:"id"`
	TenantID          string     `json:"tenant_id"`
	SubjectID         string     `json:"subject_id"`
	Purpose           string     `json:"purpose"`
	AllowedAgentIDs   []string   `json:"allowed_agent_ids,omitempty"`
	AllowedBindingIDs []string   `json:"allowed_binding_ids,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty"`
	RotatedFrom       string     `json:"rotated_from,omitempty"`
	Digest            []byte     `json:"-"`
	Cipher            []byte     `json:"-"`
}

func (k AccessCredential) Principal() Principal {
	return Principal{TenantID: k.TenantID, SubjectType: "application", SubjectID: k.SubjectID, AllowedAgentIDs: k.AllowedAgentIDs, AllowedBindingIDs: k.AllowedBindingIDs}
}

type CredentialRepository interface {
	ResolveCredentialDigest(context.Context, []byte) (AccessCredential, error)
	TenantEnabled(context.Context, string) (bool, error)
}

func Precondition(missing bool) *Error {
	if missing {
		return &Error{Code: "PRECONDITION_REQUIRED", Message: "If-Match is required", HTTPStatus: 428}
	}
	return &Error{Code: "PRECONDITION_FAILED", Message: "resource has changed", HTTPStatus: 412}
}
func Forbidden() *Error {
	return &Error{Code: "FORBIDDEN", Message: "credential purpose does not allow this operation", HTTPStatus: 403}
}
