package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

type CLIAuthBinding struct {
	ProviderID   string `json:"provider_id"`
	Mode         string `json:"mode"`
	ConnectionID string `json:"connection_id,omitempty"`
}

func (b CLIAuthBinding) Validate() error {
	if b.ProviderID == "" || len(b.ProviderID) > 96 || (b.Mode != "user" && b.Mode != "project") || (b.Mode == "user" && b.ConnectionID != "") || (b.Mode == "project" && b.ConnectionID == "") {
		return Invalid("INVALID_CLI_AUTH", "authorization requires a provider and an explicit project connection or trusted user mode")
	}
	return nil
}

type CLIAuthProvider struct {
	ID              string   `json:"id"`
	Label           string   `json:"label,omitempty"`
	Kind            string   `json:"kind"`
	EnvironmentID   string   `json:"environment_id,omitempty"`
	LoginCommand    []string `json:"login_command,omitempty"`
	StatusCommand   []string `json:"status_command,omitempty"`
	LogoutCommand   []string `json:"logout_command,omitempty"`
	ProfileEnv      string   `json:"profile_env,omitempty"`
	FeishuBindingID string   `json:"feishu_binding_id,omitempty"`
	Scopes          []string `json:"scopes,omitempty"`
	TokenEnv        string   `json:"token_env,omitempty"`
	AppIDEnv        string   `json:"app_id_env,omitempty"`
}
type CLIConnection struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	ProviderID string     `json:"provider_id"`
	Mode       string     `json:"mode"`
	UserID     string     `json:"user_id,omitempty"`
	Label      string     `json:"label,omitempty"`
	Status     string     `json:"status"`
	Version    int64      `json:"-"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}
type CreateCLIConnection struct {
	ProviderID string            `json:"provider_id"`
	Mode       string            `json:"mode,omitempty"`
	UserID     string            `json:"user_id,omitempty"`
	Label      string            `json:"label,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
}
type CLIAuthSession struct {
	ID           string    `json:"id"`
	ConnectionID string    `json:"connection_id"`
	ConnectURL   string    `json:"connect_url"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// Ephemeral material is never serializable into model requests or durable Run snapshots.
type CLIAuthMaterial struct {
	Env        map[string]string `json:"-"`
	Profile    string            `json:"-"`
	ProfileEnv string            `json:"-"`
}
type CLIAuthResolver interface {
	ResolveCLIAuth(context.Context, string, string, CLIAuthBinding) (CLIAuthMaterial, error)
}

func (r Run) PersonalCredentialsAllowed() bool {
	return r.InitiatedBy.SubjectType == "application" && r.InitiatedBy.UserID != nil && *r.InitiatedBy.UserID != "" && (!strings.HasPrefix(r.InitiatedBy.SubjectID, "channel:") || r.CredentialContext == "private")
}
func FeishuUserID(appID, openID string) string {
	sum := sha256.Sum256([]byte(appID + "\x00" + openID))
	return "feishu:" + hex.EncodeToString(sum[:])
}
