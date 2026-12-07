package application

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const resourceCredentialData = "_resource_credentials"
const ownedCredentialPrefix = "owned:"

var environmentName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type ResourceCredentials struct {
	Value     *string           `json:"value,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	RemoveEnv []string          `json:"remove_env,omitempty"`
}

func (c ResourceCredentials) Empty() bool {
	return c.Value == nil && len(c.Env) == 0 && len(c.RemoveEnv) == 0
}

func credentialSlots(kind string) (string, bool) {
	switch kind {
	case "model", "feishu":
		return "", true
	case "mcp":
		return "env", true
	case "account":
		return "secret_env", false
	default:
		return "", false
	}
}

// BindResource encrypts supplied values into the configuration revision. The
// resource write then publishes config and credentials together.
func (s *Secrets) BindResource(ctx context.Context, resource *domain.Resource, patch ResourceCredentials) error {
	envKey, hasValue := credentialSlots(resource.Kind)
	if (patch.Value != nil && !hasValue) || (envKey == "" && (len(patch.Env) != 0 || len(patch.RemoveEnv) != 0)) {
		return fmt.Errorf("%w: credential type is unsupported for this resource", domain.ErrInvalid)
	}
	if envKey == "" && !hasValue {
		return nil
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(resource.Data, &data); err != nil || data == nil {
		return domain.ErrInvalid
	}
	delete(data, resourceCredentialData)

	ciphertexts := make(map[string]string)
	if resource.Version > 0 {
		current, err := s.catalog.GetResource(ctx, resource.Tenant, resource.Kind, resource.ID, 0)
		if err != nil {
			return err
		}
		if current.Version != resource.Version {
			return domain.ErrConflict
		}
		var private struct {
			Ciphertexts map[string]string `json:"_resource_credentials"`
		}
		if err = json.Unmarshal(current.Data, &private); err != nil {
			return err
		}
		for field, value := range private.Ciphertexts {
			ciphertexts[field] = value
		}
	}

	prefix := ownedCredentialPrefix + resource.Kind + ":" + resource.ID + ":"
	set := func(field, raw string) (string, error) {
		ref := prefix + field
		encrypted, err := s.Seal(resource.Tenant, ref, raw)
		if err == nil {
			ciphertexts[field] = encrypted
		}
		return ref, err
	}
	if patch.Value != nil {
		ref, err := set("primary", strings.TrimSpace(*patch.Value))
		if err != nil {
			return err
		}
		data["secret_ref"], _ = json.Marshal(ref)
	}
	if len(patch.Env) > 0 || len(patch.RemoveEnv) > 0 {
		refs := make(map[string]string)
		if old := data[envKey]; old != nil {
			if err := json.Unmarshal(old, &refs); err != nil {
				return domain.ErrInvalid
			}
			if refs == nil {
				refs = make(map[string]string)
			}
		}
		for _, name := range patch.RemoveEnv {
			delete(refs, name)
			delete(ciphertexts, "env/"+name)
		}
		for name, value := range patch.Env {
			if !environmentName.MatchString(name) {
				return fmt.Errorf("%w: invalid environment variable name", domain.ErrInvalid)
			}
			ref, err := set("env/"+name, value)
			if err != nil {
				return err
			}
			refs[name] = ref
		}
		data[envKey], _ = json.Marshal(refs)
	}
	if len(ciphertexts) != 0 {
		data[resourceCredentialData], _ = json.Marshal(ciphertexts)
	}
	resource.Data, _ = json.Marshal(data)
	return nil
}

func WithoutResourceCiphertexts(resource domain.Resource) domain.Resource {
	var data map[string]json.RawMessage
	if json.Unmarshal(resource.Data, &data) == nil && data[resourceCredentialData] != nil {
		delete(data, resourceCredentialData)
		resource.Data, _ = json.Marshal(data)
	}
	return resource
}

// SecretForResource resolves a credential from the selected resource revision.
// Deployment and standalone credential references keep their independent lookup.
func (s *Secrets) SecretForResource(ctx context.Context, resource domain.Resource, ref string) (string, error) {
	if !strings.HasPrefix(ref, ownedCredentialPrefix) {
		return s.Secret(ctx, resource.Tenant, ref)
	}
	kind, id, field, err := ownedResourceRef(ref)
	if err != nil {
		return "", err
	}
	if resource.Kind != kind || resource.ID != id {
		return "", domain.ErrInvalid
	}
	return s.openResourceCredential(resource, ref, field)
}

func (s *Secrets) owned(ctx context.Context, tenant, ref string) (string, error) {
	kind, id, field, err := ownedResourceRef(ref)
	if err != nil {
		return "", err
	}
	resource, err := s.catalog.GetResource(ctx, tenant, kind, id, 0)
	if err != nil {
		return "", fmt.Errorf("resource credential is unavailable")
	}
	return s.openResourceCredential(resource, ref, field)
}

func ownedResourceRef(ref string) (kind, id, field string, err error) {
	parts := strings.SplitN(strings.TrimPrefix(ref, ownedCredentialPrefix), ":", 3)
	if len(parts) != 3 || parts[1] == "" {
		return "", "", "", domain.ErrInvalid
	}
	envKey, hasValue := credentialSlots(parts[0])
	envName, isEnv := strings.CutPrefix(parts[2], "env/")
	if !(hasValue && parts[2] == "primary") && !(envKey != "" && isEnv && environmentName.MatchString(envName)) {
		return "", "", "", domain.ErrInvalid
	}
	return parts[0], parts[1], parts[2], nil
}

func (s *Secrets) openResourceCredential(resource domain.Resource, ref, field string) (string, error) {
	var data struct {
		Ciphertexts map[string]string `json:"_resource_credentials"`
	}
	if json.Unmarshal(resource.Data, &data) != nil || data.Ciphertexts[field] == "" {
		return "", fmt.Errorf("resource credential is unavailable")
	}
	return s.Open(resource.Tenant, ref, data.Ciphertexts[field])
}
