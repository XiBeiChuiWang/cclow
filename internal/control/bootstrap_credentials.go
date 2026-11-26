package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"strconv"
	"strings"
)

func bootstrapSecretID(tenant, env string) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + env))
	return "bootstrap_env_" + hex.EncodeToString(sum[:12])
}

// Import trusted bootstrap environment credentials into the versioned vault.
// Restart may refresh the imported secret, but cannot alter admitted snapshots.
// Profiles replaced through management are never restored from bootstrap values.
func (m *Manager) importBootstrapModelCredentials(ctx context.Context) error {
	sources := map[string]string{}
	for registered := range m.allowed {
		parts := strings.Split(registered, "\x00")
		if len(parts) == 3 && parts[1] == "model" {
			sources[parts[0]+"\x00"+bootstrapSecretID(parts[0], parts[2])] = parts[2]
		}
	}
	projects, _, e := m.Store.ConfigurationSnapshot(ctx)
	if e != nil {
		return e
	}
	handled := map[string]core.SecretRef{}
	for tenant, records := range projects {
		for _, record := range records {
			if record.Kind != "model-profiles" || record.Retired {
				continue
			}
			var profile core.ModelConfig
			if e = json.Unmarshal(record.Body, &profile); e != nil {
				return e
			}
			env := profile.APIKeyEnv
			if env == "" && profile.CredentialRef != nil && profile.CredentialRef.Scope == core.ScopeProject {
				env = sources[tenant+"\x00"+profile.CredentialRef.ID]
			}
			if env == "" || strings.HasPrefix(env, "secret:") || !m.AllowEnv(tenant, "model", env) {
				continue
			}
			clear := os.Getenv(env)
			if clear == "" {
				continue
			}
			if m.Vault == nil {
				return core.Invalid("VAULT_NOT_CONFIGURED", "deployment master key is required to version bootstrap model credentials")
			}
			identity := tenant + "\x00" + env
			ref, done := handled[identity]
			if !done {
				ref = core.SecretRef{Scope: core.ScopeProject, ID: bootstrapSecretID(tenant, env)}
				old, cipher, err := m.Store.GetPrivateResource(ctx, tenant, "secrets", ref.ID)
				expected := int64(0)
				needsWrite := true
				if err == nil {
					expected = old.Version
					var meta struct {
						Purpose     string `json:"purpose"`
						Description string `json:"description"`
						Disabled    bool   `json:"disabled"`
					}
					if e = json.Unmarshal(old.Body, &meta); e != nil {
						return e
					}
					if meta.Purpose != "model" || meta.Description != "Bootstrap model credential: "+env {
						return core.Conflict("BOOTSTRAP_CREDENTIAL_CONFLICT", "reserved bootstrap credential ID is already in use")
					}
					if old.Retired || meta.Disabled {
						needsWrite = false
					} else {
						previous, e := m.Vault.OpenScoped(core.ScopeProject, tenant, ref.ID, old.Version, "model", cipher)
						if e != nil {
							return e
						}
						needsWrite = string(previous) != clear
					}
				} else if core.AsError(err).HTTPStatus != 404 {
					return err
				}
				if needsWrite {
					body := map[string]json.RawMessage{"id": j(ref.ID), "purpose": j("model"), "description": j("Bootstrap model credential: " + env), "value": j(clear)}
					raw, encrypted, e := m.prepareSecret(ctx, core.ScopeProject, tenant, ref.ID, body, expected)
					if e != nil {
						return e
					}
					sum := sha256.Sum256([]byte(clear))
					key := "bootstrap-env-v1-" + hex.EncodeToString(sum[:12]) + "-" + strconv.FormatInt(expected+1, 10)
					if _, _, e = m.Store.MutateResource(ctx, core.Principal{TenantID: tenant, SubjectType: "admin", SubjectID: "bootstrap"}, core.ResourceMutation{Kind: "secrets", ID: ref.ID, Body: raw, Private: encrypted, ExpectedVersion: expected, Key: key}); e != nil {
						return e
					}
				}
				handled[identity] = ref
			}
			if profile.APIKeyEnv != "" {
				var body map[string]json.RawMessage
				json.Unmarshal(record.Body, &body)
				delete(body, "api_key_env")
				body["credential_ref"] = j(ref)
				if _, _, e = m.Store.MutateResource(ctx, core.Principal{TenantID: tenant, SubjectType: "admin", SubjectID: "bootstrap"}, core.ResourceMutation{Kind: record.Kind, ID: record.ID, Body: j(body), ExpectedVersion: record.Version, Key: "bootstrap-model-ref-v1"}); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
