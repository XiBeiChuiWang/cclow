package domain

import (
	"errors"
	"time"
)

var ErrUserDisabled = errors.New("project user is disabled")

type UserIdentity struct {
	Source      string `json:"source"`
	Issuer      string `json:"issuer"`
	Subject     string `json:"subject"`
	Application string `json:"application"`
}

type ProjectUser struct {
	ID          string         `json:"id"`
	Tenant      string         `json:"tenant_id"`
	DisplayName string         `json:"display_name,omitempty"`
	Enabled     bool           `json:"enabled"`
	CreatedAt   time.Time      `json:"created_at"`
	LastSeenAt  time.Time      `json:"last_seen_at"`
	Identities  []UserIdentity `json:"identities"`
}

// CLIAccountMetadata is provider-verified display information.
type CLIAccountMetadata struct {
	ProviderAccountID string     `json:"provider_account_id"`
	Login             string     `json:"login,omitempty"`
	DisplayName       string     `json:"display_name,omitempty"`
	Issuer            string     `json:"issuer,omitempty"`
	Scopes            []string   `json:"scopes,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	RefreshExpiresAt  *time.Time `json:"refresh_expires_at,omitempty"`
	RefreshAvailable  bool       `json:"refresh_available,omitempty"`
}

type UserAuthorization struct {
	ID           string              `json:"id"`
	Provider     string              `json:"provider"`
	Status       string              `json:"status"`
	AuthorizedAt *time.Time          `json:"authorized_at,omitempty"`
	Metadata     *CLIAccountMetadata `json:"metadata,omitempty"`
}

// PersonalScheduleIdentity identifies the authorized creator of a private plan.
type PersonalScheduleIdentity struct {
	UserID    string `json:"user_id"`
	BindingID string `json:"binding_id"`
	AppID     string `json:"app_id"`
	OpenID    string `json:"open_id"`
}
