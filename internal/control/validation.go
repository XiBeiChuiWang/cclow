package control

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
)

func (m *Manager) validateResource(ctx context.Context, tenant, kind string, raw []byte, all []core.ControlResource) error {
	var target any
	switch kind {
	case "tenant":
		target = &struct {
			ID                   string             `json:"id"`
			Enabled              *bool              `json:"enabled,omitempty"`
			Name                 string             `json:"name,omitempty"`
			Description          string             `json:"description,omitempty"`
			DefaultModel         string             `json:"default_model_profile_id,omitempty"`
			DefaultMaxSteps      int                `json:"default_max_steps,omitempty"`
			DefaultMaxAttempts   int                `json:"default_max_attempts,omitempty"`
			DefaultMaxRunSeconds int                `json:"default_max_run_seconds,omitempty"`
			DefaultContext       core.ContextPolicy `json:"default_context,omitempty"`
			Limits               core.TenantLimits  `json:"limits,omitempty"`
		}{}
	case "model-profiles":
		target = &core.ModelConfig{}
	case "environments":
		target = &config.EnvironmentProfile{}
	case "cli-bindings":
		target = &config.CLIBinding{}
	case "agents":
		var fields map[string]json.RawMessage
		json.Unmarshal(raw, &fields)
		if _, ok := fields["model_profile_id"]; ok {
			return core.Invalid("MODEL_REF_REQUIRED", "use explicit model_ref scope and id")
		}
		if _, ok := fields["summary_model_profile_id"]; ok {
			return core.Invalid("MODEL_REF_REQUIRED", "use explicit summary_model_ref")
		}
		var agent config.Agent
		if e := Decode(raw, &agent); e != nil {
			return e
		}
		if agent.ModelRef == nil {
			return core.Invalid("MODEL_REF_REQUIRED", "model_ref scope and id required")
		}
		target = &config.Agent{}
	case "channel-bindings":
		target = &config.Binding{}
	case "mcp-servers":
		target = &core.MCPServer{}
	case "knowledge-sources":
		target = &core.KnowledgeSource{}
	case "webhook-endpoints":
		target = &core.WebhookEndpoint{}
	case "skills":
		target = &struct {
			ID string `json:"id"`
			core.SkillSource
		}{}
	case "secrets":
		return nil
	case "process-tools":
		target = &core.ProcessTool{}
	default:
		return core.NotFound()
	}
	if e := Decode(raw, target); e != nil {
		return e
	}
	if cli, ok := target.(*config.CLIBinding); ok {
		if cli.Auth != nil {
			if e := cli.Auth.Validate(); e != nil {
				return e
			}
			provider, e := m.Store.GetCLIAuthProvider(ctx, tenant, cli.Auth.ProviderID)
			if e != nil {
				return core.Invalid("INVALID_CLI_AUTH", "authorization provider must exist in this project")
			}
			if provider.Kind == "cli_profile" && provider.EnvironmentID != "" && provider.EnvironmentID != cli.EnvironmentID {
				return core.Invalid("INVALID_CLI_AUTH", "profile authorization environment must match CLI binding")
			}
			if cli.Auth.Mode == "project" {
				connection, _, e := m.Store.GetCLIConnection(ctx, tenant, cli.Auth.ConnectionID)
				if e != nil || connection.Mode != "project" || connection.ProviderID != cli.Auth.ProviderID {
					return core.Invalid("INVALID_CLI_AUTH", "project connection must belong to this project and provider")
				}
			}
		}
		if len(cli.Command) == 0 || len(cli.Command) > 64 || !strings.HasPrefix(cli.Command[0], "/") {
			return core.Invalid("INVALID_CLI_BINDING", "absolute container command is required")
		}
		for _, arg := range cli.Command {
			if strings.ContainsRune(arg, 0) || len(arg) > 65536 {
				return core.Invalid("INVALID_CLI_BINDING", "command argument is invalid")
			}
		}
	}
	return m.validateReferences(tenant, kind, raw, all)
}
func (m *Manager) validateReferences(tenant, kind string, raw []byte, all []core.ControlResource) error {
	var object any
	if json.Unmarshal(raw, &object) != nil {
		return core.Invalid("INVALID_CONFIGURATION", "invalid resource JSON")
	}
	check := func(ref, purpose string) error {
		if ref == "" {
			return nil
		}
		if strings.HasPrefix(ref, "secret:") {
			parsed, ok := core.ParseSecretReference(ref)
			if !ok || parsed.Scope != core.ScopeProject || parsed.Version != "" {
				return core.Invalid("INVALID_SECRET_REFERENCE", "project secret reference required")
			}
			id := parsed.ID
			for _, r := range all {
				if r.Kind == "secrets" && r.ID == id && !r.Retired {
					var s struct {
						Purpose string `json:"purpose"`
					}
					json.Unmarshal(r.Body, &s)
					if s.Purpose == purpose {
						return nil
					}
				}
			}
			return core.Invalid("INVALID_SECRET_REFERENCE", "secret must exist in this tenant with the required purpose")
		}
		if !m.AllowEnv(tenant, purpose, ref) {
			return core.Invalid("INVALID_SECRET_REFERENCE", "unregistered environment reference is not allowed")
		}
		return nil
	}
	var walk func(any) error
	walk = func(v any) error {
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				if k == "credential_ref" {
					raw, _ := json.Marshal(item)
					var ref core.SecretRef
					if json.Unmarshal(raw, &ref) != nil || ref.Scope != core.ScopeProject || ref.Version != "" || !config.ValidID(ref.ID) {
						return core.Invalid("INVALID_SECRET_REFERENCE", "project model requires a project credential")
					}
					if e := check("secret:"+ref.ID, "model"); e != nil {
						return e
					}
					continue
				}
				purpose := ""
				switch k {
				case "api_key_env":
					purpose = "model"
					if kind == "knowledge-sources" {
						purpose = "retrieval"
					}
				case "bearer_token_env":
					purpose = "mcp"
				case "signing_key_env":
					purpose = "webhook"
				case "app_secret_env", "verification_token_env", "encrypt_key_env":
					purpose = "channel"
				}
				if purpose != "" {
					ref, ok := item.(string)
					if !ok {
						return core.Invalid("INVALID_SECRET_REFERENCE", "secret reference must be a string")
					}
					if e := check(ref, purpose); e != nil {
						return e
					}
					continue
				}
				if k == "cli_env_refs" || k == "env_refs" || k == "keys" {
					entries, ok := item.(map[string]any)
					if !ok {
						return core.Invalid("INVALID_SECRET_REFERENCE", "secret reference map required")
					}
					p := "cli"
					if k == "keys" {
						p = "webhook"
					}
					for _, v := range entries {
						ref, ok := v.(string)
						if !ok {
							return core.Invalid("INVALID_SECRET_REFERENCE", "secret reference must be a string")
						}
						if e := check(ref, p); e != nil {
							return e
						}
					}
					continue
				}
				if e := walk(item); e != nil {
					return e
				}
			}
		case []any:
			for _, item := range x {
				if e := walk(item); e != nil {
					return e
				}
			}
		}
		return nil
	}
	return walk(object)
}
