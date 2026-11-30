package core

import "strings"

const (
	ScopeProject  = "project"
	ScopePlatform = "platform"
)

type ModelRef struct {
	Scope string `json:"scope"`
	ID    string `json:"id"`
}
type SecretRef struct {
	Scope   string `json:"scope"`
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
}

func (r SecretRef) Reference() string {
	value := "secret:" + r.Scope + ":" + r.ID
	if r.Version != "" {
		value += "@" + r.Version
	}
	return value
}

// ParseSecretReference accepts the historical project-only spelling for durable
// data migration. New model configuration uses an explicit typed scope.
func ParseSecretReference(value string) (SecretRef, bool) {
	if !strings.HasPrefix(value, "secret:") {
		return SecretRef{}, false
	}
	raw := strings.TrimPrefix(value, "secret:")
	version := ""
	if before, after, ok := strings.Cut(raw, "@"); ok {
		raw, version = before, after
	}
	scope, id := ScopeProject, raw
	if a, b, ok := strings.Cut(raw, ":"); ok {
		scope, id = a, b
	}
	return SecretRef{Scope: scope, ID: id, Version: version}, true
}
func (m ModelConfig) CredentialReference() string {
	if m.CredentialRef != nil {
		return m.CredentialRef.Reference()
	}
	return m.APIKeyEnv
}
