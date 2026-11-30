package control

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
)

func (m *Manager) PlatformGet(ctx context.Context, kind, id string) (core.ControlResource, error) {
	r, e := m.Store.GetPlatformResource(ctx, kind, id)
	if e == nil && r.Retired {
		return r, core.NotFound()
	}
	return r, e
}
func (m *Manager) privateResource(ctx context.Context, scope, tenant, id string) (core.ControlResource, []byte, error) {
	if scope == core.ScopePlatform {
		return m.Store.GetPrivatePlatformResource(ctx, "secrets", id)
	}
	return m.Store.GetPrivateResource(ctx, tenant, "secrets", id)
}

func (m *Manager) prepareSecret(ctx context.Context, scope, tenant, id string, body map[string]json.RawMessage, expected int64) (json.RawMessage, []byte, error) {
	if m.Vault == nil {
		return nil, nil, core.Invalid("VAULT_NOT_CONFIGURED", "deployment master key is required")
	}
	var in struct {
		ID          string  `json:"id"`
		Purpose     string  `json:"purpose"`
		Value       *string `json:"value,omitempty"`
		Disabled    bool    `json:"disabled,omitempty"`
		Description string  `json:"description,omitempty"`
		Mask        string  `json:"mask,omitempty"`
	}
	if e := Decode(j(body), &in); e != nil {
		return nil, nil, e
	}
	if !validPurpose(in.Purpose) || (scope == core.ScopePlatform && in.Purpose != "model") {
		return nil, nil, core.Invalid("INVALID_SECRET_PURPOSE", "platform secrets are model-only; secret purpose is immutable")
	}
	var old core.ControlResource
	var previous []byte
	if expected > 0 {
		var e error
		old, previous, e = m.privateResource(ctx, scope, tenant, id)
		if e != nil {
			return nil, nil, e
		}
		var meta struct {
			Purpose string `json:"purpose"`
		}
		if json.Unmarshal(old.Body, &meta) != nil || meta.Purpose != in.Purpose {
			return nil, nil, core.Invalid("INVALID_SECRET_PURPOSE", "secret purpose cannot change")
		}
	}
	var clear []byte
	if in.Value != nil {
		if len(*in.Value) == 0 || len(*in.Value) > 65536 {
			return nil, nil, core.Invalid("INVALID_SECRET_VALUE", "secret value must contain 1 to 65536 bytes")
		}
		clear = []byte(*in.Value)
	} else if expected > 0 {
		var e error
		clear, e = m.Vault.OpenScoped(scope, tenant, id, old.Version, in.Purpose, previous)
		if e != nil {
			return nil, nil, e
		}
	} else {
		return nil, nil, core.Invalid("SECRET_VALUE_REQUIRED", "value is required")
	}
	cipher, e := m.Vault.SealScoped(scope, tenant, id, expected+1, in.Purpose, clear)
	if e != nil {
		return nil, nil, e
	}
	delete(body, "value")
	body["mask"] = j("********")
	return j(body), cipher, nil
}

func (m *Manager) PlatformMutate(ctx context.Context, p core.Principal, kind, id string, raw []byte, expected int64, retired bool, key string, requestHash []byte) (core.ControlResource, bool, error) {
	if !p.IsAdmin() {
		return core.ControlResource{}, false, core.Forbidden()
	}
	if kind != "model-profiles" && kind != "secrets" && kind != "skills" && kind != "skill-groups" {
		return core.ControlResource{}, false, core.NotFound()
	}
	if !config.ValidID(id) {
		return core.ControlResource{}, false, core.Invalid("INVALID_CONFIGURATION", "resource ID must contain 1-96 ASCII letters, digits, hyphens or underscores; dots and spaces are not allowed")
	}
	if len(raw) > 256<<10 {
		return core.ControlResource{}, false, core.Invalid("INVALID_CONFIGURATION", "platform resource body must not exceed 256 KiB")
	}
	if len(requestHash) == 0 {
		sum := sha256.Sum256(j(struct {
			Body    json.RawMessage
			Version int64
			Retired bool
		}{raw, expected, retired}))
		requestHash = sum[:]
	}
	if out, found, e := m.Store.LookupPlatformRequest(ctx, p, kind, id, key, requestHash); e != nil || found {
		return out, found, e
	}
	var body map[string]json.RawMessage
	if json.Unmarshal(raw, &body) != nil || body == nil {
		return core.ControlResource{}, false, core.Invalid("INVALID_CONFIGURATION", "resource object required")
	}
	body["id"] = j(id)
	var private []byte
	switch kind {
	case "secrets":
		var e error
		raw, private, e = m.prepareSecret(ctx, core.ScopePlatform, "", id, body, expected)
		if e != nil {
			return core.ControlResource{}, false, e
		}
	case "skills":
		raw = j(body)
		if !retired {
			var e error
			raw, e = m.preparePublicSkill(ctx, raw)
			if e != nil {
				return core.ControlResource{}, false, e
			}
		}
	case "skill-groups":
		var group publicSkillGroup
		if e := Decode(j(body), &group); e != nil {
			return core.ControlResource{}, false, e
		}
		raw = j(group)
	case "model-profiles":
		var profile core.ModelConfig
		if e := Decode(j(body), &profile); e != nil {
			return core.ControlResource{}, false, e
		}
		if profile.CredentialRef == nil || profile.CredentialRef.Scope != core.ScopePlatform || profile.CredentialRef.Version != "" || profile.APIKeyEnv != "" {
			return core.ControlResource{}, false, core.Invalid("INVALID_SECRET_REFERENCE", "public models require a platform model credential reference")
		}
		raw = j(body)
	}
	return m.mutatePlatformResource(ctx, p, core.ResourceMutation{
		Kind: kind, ID: id, Body: raw, Private: private,
		ExpectedVersion: expected, Retired: retired, Key: key, RequestHash: requestHash,
	})
}

func (m *Manager) mutatePlatformResource(ctx context.Context, p core.Principal, mutation core.ResourceMutation) (core.ControlResource, bool, error) {
	return m.Store.MutatePlatformResource(ctx, p, mutation, func(ctx context.Context, resources []core.ControlResource, lookupRevision storemysql.PlatformRevisionLookup) error {
		if len(resources) > 1024 {
			return core.Invalid("RESOURCE_LIMIT", "at most 1024 platform resources")
		}
		if mutation.Kind == "skill-groups" {
			if mutation.Retired {
				return nil
			}
			return validatePublicSkillGroup(mutation.Body, resources, lookupRevision)
		}
		for _, r := range resources {
			if r.Retired || r.Kind != "model-profiles" {
				continue
			}
			var model core.ModelConfig
			if e := Decode(r.Body, &model); e != nil {
				return e
			}
			if e := validatePlatformCredential(model, resources); e != nil {
				if mutation.Retired {
					return core.Conflict("RESOURCE_IN_USE", "platform secret is still referenced")
				}
				return e
			}
		}
		projects, _, e := m.Store.ConfigurationSnapshot(ctx)
		if e != nil {
			return e
		}
		_, e = m.composeWithPlatform(projects, resources)
		if e != nil && mutation.Retired {
			return core.Conflict("RESOURCE_IN_USE", "public model is still referenced by a project Agent")
		}
		return e
	})
}
func validatePlatformCredential(model core.ModelConfig, all []core.ControlResource) error {
	ref := model.CredentialRef
	if ref == nil || ref.Scope != core.ScopePlatform || !config.ValidID(ref.ID) || ref.Version != "" || model.APIKeyEnv != "" {
		return core.Invalid("INVALID_SECRET_REFERENCE", "public model requires a platform credential")
	}
	for _, r := range all {
		if r.Kind != "secrets" || r.ID != ref.ID || r.Retired {
			continue
		}
		var meta struct {
			Purpose string `json:"purpose"`
		}
		if json.Unmarshal(r.Body, &meta) == nil && meta.Purpose == "model" {
			return nil
		}
	}
	return core.Invalid("INVALID_SECRET_REFERENCE", "platform model credential does not exist")
}

type AvailableModel struct {
	core.ModelConfig
	Scope      string `json:"scope"`
	Version    int64  `json:"version"`
	RevisionID string `json:"revision_id"`
}

func (m *Manager) AvailableModels(ctx context.Context, tenant string) ([]AvailableModel, error) {
	projects, platform, e := m.Store.ConfigurationSnapshot(ctx)
	if e != nil {
		return nil, e
	}
	var result []AvailableModel
	for _, group := range []struct {
		scope   string
		records []core.ControlResource
	}{{core.ScopeProject, projects[tenant]}, {core.ScopePlatform, platform}} {
		for _, r := range group.records {
			if r.Kind != "model-profiles" || r.Retired {
				continue
			}
			var profile core.ModelConfig
			if e = json.Unmarshal(r.Body, &profile); e != nil {
				return nil, e
			}
			if profile.Disabled {
				continue
			}
			result = append(result, AvailableModel{profile, group.scope, r.Version, r.RevisionID})
		}
	}
	return result, nil
}
