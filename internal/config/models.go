package config

import (
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"net/url"
)

func normalizeModels(profiles *[]core.ModelConfig, scope string, reserved map[string]bool) (map[string]bool, error) {
	models := map[string]bool{}
	for mi := range *profiles {
		m := &(*profiles)[mi]
		if !validID(m.ID) || models[m.ID] || m.ModelID == "" || !validModelCredential(*m, scope) || reserved[m.APIKeyEnv] {
			return nil, fmt.Errorf("invalid or duplicate model configuration")
		}
		models[m.ID] = true
		if m.Protocol == "" {
			m.Protocol = "openai_chat"
		}
		if m.Protocol != "openai_chat" && m.Protocol != "openai_responses" {
			return nil, fmt.Errorf("unsupported model protocol")
		}
		u, e := url.Parse(m.Endpoint)
		if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("invalid model endpoint")
		}
		if m.ContextWindow == 0 {
			m.ContextWindow = 64000
		}
		if m.MaxOutputTokens == 0 {
			m.MaxOutputTokens = 4096
		}
		if m.TimeoutSeconds == 0 {
			m.TimeoutSeconds = 120
		}
		if m.ContextWindow < 1024 || m.MaxOutputTokens < 1 || m.MaxOutputTokens >= m.ContextWindow || m.TimeoutSeconds < 1 || m.TimeoutSeconds > 3600 {
			return nil, fmt.Errorf("invalid model limits")
		}
		for k := range m.Parameters {
			if k == "model" || k == "messages" || k == "stream" || k == "stream_options" || k == "tools" || k == "max_tokens" {
				return nil, fmt.Errorf("reserved model parameter")
			}
			if m.Protocol == "openai_responses" {
				switch k {
				case "input", "store", "previous_response_id", "conversation", "background", "max_output_tokens", "max_completion_tokens", "include":
					return nil, fmt.Errorf("reserved Responses model parameter")
				}
			}
		}
	}
	return models, nil
}

func validModelCredential(m core.ModelConfig, scope string) bool {
	if m.CredentialRef == nil {
		return scope == core.ScopeProject && validSecretRef(m.APIKeyEnv)
	}
	r := m.CredentialRef
	return m.APIKeyEnv == "" && r.Scope == scope && validID(r.ID) && (r.Version == "" || validID(r.Version))
}
func (c *Config) lookupModel(t Tenant, ref *core.ModelRef) (core.ModelConfig, bool) {
	if ref == nil || !validID(ref.ID) {
		return core.ModelConfig{}, false
	}
	var models []core.ModelConfig
	switch ref.Scope {
	case core.ScopeProject:
		models = t.Models
	case core.ScopePlatform:
		models = c.PlatformModels
	default:
		return core.ModelConfig{}, false
	}
	for _, m := range models {
		if m.ID == ref.ID {
			return m, true
		}
	}
	return core.ModelConfig{}, false
}
func ModelVersionKey(tenant string, ref core.ModelRef) string {
	if ref.Scope == core.ScopePlatform {
		tenant = ""
	}
	b, _ := json.Marshal([]string{ref.Scope, tenant, ref.ID})
	return string(b)
}
func (a Agent) MarshalJSON() ([]byte, error) {
	if a.ModelRef != nil && a.ModelProfileID != "" {
		return nil, fmt.Errorf("conflicting model references")
	}
	if a.SummaryModelRef != nil && a.SummaryModelProfileID != "" {
		return nil, fmt.Errorf("conflicting summary model references")
	}
	type plain Agent
	if a.ModelRef == nil && a.ModelProfileID != "" {
		a.ModelRef = &core.ModelRef{Scope: core.ScopeProject, ID: a.ModelProfileID}
	}
	if a.SummaryModelRef == nil && a.SummaryModelProfileID != "" {
		a.SummaryModelRef = &core.ModelRef{Scope: core.ScopeProject, ID: a.SummaryModelProfileID}
	}
	a.ModelProfileID = ""
	a.SummaryModelProfileID = ""
	return json.Marshal(plain(a))
}
