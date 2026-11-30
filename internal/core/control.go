package core

import (
	"context"
	"encoding/json"
	"time"
)

const (
	PurposeAdmin = "admin"
	// Historical purposes are retained only to identify credentials requiring migration.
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
	Scope      string          `json:"scope,omitempty"`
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
	DefaultEnvironment json.RawMessage // Provisioned atomically with a newly created tenant.
	Kind, ID, Key      string
	Body               json.RawMessage
	Private            []byte
	ExpectedVersion    int64
	Retired            bool
	RequestHash        []byte
	Validate           func(context.Context, []ControlResource) error
}
type AccessCredential struct {
	ID                string     `json:"id"`
	TenantID          string     `json:"tenant_id"`
	SubjectID         string     `json:"subject_id"`
	Purpose           string     `json:"purpose"`
	AllowedAgentIDs   []string   `json:"allowed_agent_ids"`
	AllowedBindingIDs []string   `json:"-"` // legacy decode only; never a new grant
	CreatedAt         time.Time  `json:"created_at"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty"`
	RotatedFrom       string     `json:"rotated_from,omitempty"`
	Digest            []byte     `json:"-"`
	Cipher            []byte     `json:"-"`
}

func (k *AccessCredential) UnmarshalJSON(raw []byte) error {
	type value AccessCredential
	var decoded value
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	var legacy struct {
		Bindings []string `json:"allowed_binding_ids"`
	}
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return err
	}
	*k = AccessCredential(decoded)
	k.AllowedBindingIDs = legacy.Bindings
	return nil
}

func (k AccessCredential) Principal() Principal {
	return Principal{TenantID: k.TenantID, SubjectType: "application", SubjectID: k.SubjectID, AllowedAgentIDs: k.AllowedAgentIDs}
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

type CallScope struct {
	ExecutionAttemptID string `json:"execution_attempt_id,omitempty"`
	RunID              string `json:"run_id,omitempty"`
	AttemptID          string `json:"attempt_id,omitempty"`
	InvocationID       string `json:"invocation_id,omitempty"`
	OperationID        string `json:"operation_id,omitempty"`
	DeliveryID         string `json:"delivery_id,omitempty"`
}
type callScopeKey struct{}

func WithCallScope(ctx context.Context, s CallScope) context.Context {
	return context.WithValue(ctx, callScopeKey{}, s)
}
func CurrentCallScope(ctx context.Context) CallScope {
	s, _ := ctx.Value(callScopeKey{}).(CallScope)
	return s
}

type SecretUse struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Purpose   string    `json:"purpose"`
	Reference string    `json:"reference"`
	Version   string    `json:"secret_version_id"`
	Scope     CallScope `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
}
