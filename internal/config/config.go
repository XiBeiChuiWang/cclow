package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type AccessKey struct {
	TenantID          string   `json:"tenant_id"`
	SubjectID         string   `json:"subject_id"`
	KeyEnv            string   `json:"key_env"`
	AllowedAgentIDs   []string `json:"allowed_agent_ids,omitempty"`
	AllowedBindingIDs []string `json:"allowed_binding_ids,omitempty"`
}
type Database struct {
	DSNEnv string `json:"dsn_env"`
}
type Agent struct {
	ID             string `json:"id"`
	ModelProfileID string `json:"model_profile_id"`
	SystemPrompt   string `json:"system_prompt"`
	MaxSteps       int    `json:"max_steps,omitempty"`
	MaxAttempts    int    `json:"max_attempts,omitempty"`
	MaxRunSeconds  int    `json:"max_run_seconds,omitempty"`
}
type Binding struct {
	ID              string   `json:"id"`
	Kind            string   `json:"kind"`
	AgentID         string   `json:"agent_id"`
	AllowedAgentIDs []string `json:"allowed_agent_ids,omitempty"`
}
type Tenant struct {
	ID       string             `json:"id"`
	Models   []core.ModelConfig `json:"models"`
	Agents   []Agent            `json:"agents"`
	Bindings []Binding          `json:"bindings"`
}
type Config struct {
	Listen     string      `json:"listen,omitempty"`
	Database   Database    `json:"database"`
	MaxActive  int         `json:"max_active,omitempty"`
	PollMillis int         `json:"poll_millis,omitempty"`
	Tenants    []Tenant    `json:"tenants"`
	AccessKeys []AccessKey `json:"access_keys"`
}

func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open configuration: %w", err)
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 4<<20))
	d.DisallowUnknownFields()
	var c Config
	if err = d.Decode(&c); err != nil {
		return nil, fmt.Errorf("invalid configuration JSON: %w", err)
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("configuration must contain exactly one JSON object")
	}
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8080"
	}
	if c.MaxActive == 0 {
		c.MaxActive = 20
	}
	if c.PollMillis == 0 {
		c.PollMillis = 200
	}
	if c.MaxActive < 1 || c.MaxActive > 1000 || c.PollMillis < 10 || c.PollMillis > 60000 {
		return nil, fmt.Errorf("invalid runtime limits")
	}
	if c.Database.DSNEnv == "" || len(c.Tenants) == 0 || len(c.AccessKeys) == 0 {
		return nil, fmt.Errorf("database, tenants and access_keys are required")
	}
	tenantIDs := map[string]bool{}
	for ti := range c.Tenants {
		t := &c.Tenants[ti]
		if !validID(t.ID) || tenantIDs[t.ID] {
			return nil, fmt.Errorf("invalid or duplicate tenant id")
		}
		tenantIDs[t.ID] = true
		models := map[string]bool{}
		for mi := range t.Models {
			m := &t.Models[mi]
			if !validID(m.ID) || models[m.ID] || m.ModelID == "" || m.APIKeyEnv == "" {
				return nil, fmt.Errorf("invalid or duplicate model configuration")
			}
			models[m.ID] = true
			if m.Protocol == "" {
				m.Protocol = "openai_chat"
			}
			if m.Protocol != "openai_chat" {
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
			}
		}
		agents := map[string]bool{}
		for ai := range t.Agents {
			a := &t.Agents[ai]
			if !validID(a.ID) || agents[a.ID] || !models[a.ModelProfileID] {
				return nil, fmt.Errorf("invalid agent or model reference")
			}
			agents[a.ID] = true
			if a.MaxSteps == 0 {
				a.MaxSteps = 24
			}
			if a.MaxAttempts == 0 {
				a.MaxAttempts = 3
			}
			if a.MaxRunSeconds == 0 {
				a.MaxRunSeconds = 600
			}
			if a.MaxSteps < 1 || a.MaxSteps > 1000 || a.MaxAttempts < 1 || a.MaxAttempts > 10 || a.MaxRunSeconds < 1 || a.MaxRunSeconds > 86400 {
				return nil, fmt.Errorf("invalid agent limits")
			}
		}
		bindings := map[string]bool{}
		for _, b := range t.Bindings {
			if !validID(b.ID) || bindings[b.ID] || !agents[b.AgentID] {
				return nil, fmt.Errorf("invalid binding or agent reference")
			}
			bindings[b.ID] = true
			if b.Kind != "api" {
				return nil, fmt.Errorf("binding kind is not implemented in this release")
			}
			for _, id := range b.AllowedAgentIDs {
				if !agents[id] {
					return nil, fmt.Errorf("unknown allowed agent")
				}
			}
		}
	}
	for _, k := range c.AccessKeys {
		if !tenantIDs[k.TenantID] || k.SubjectID == "" || k.KeyEnv == "" {
			return nil, fmt.Errorf("invalid access key reference")
		}
		for _, t := range c.Tenants {
			if t.ID != k.TenantID {
				continue
			}
			for _, id := range k.AllowedAgentIDs {
				found := false
				for _, a := range t.Agents {
					if a.ID == id {
						found = true
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown credential agent constraint")
				}
			}
			for _, id := range k.AllowedBindingIDs {
				found := false
				for _, b := range t.Bindings {
					if b.ID == id {
						found = true
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown credential binding constraint")
				}
			}
		}
	}
	return &c, nil
}
func validID(id string) bool {
	if id == "" || len(id) > 96 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}
func (c *Config) Resolve(tenantID, bindingID, agentID string) (core.AgentConfig, error) {
	for _, t := range c.Tenants {
		if t.ID != tenantID {
			continue
		}
		for _, b := range t.Bindings {
			if b.ID != bindingID {
				continue
			}
			if agentID == "" {
				agentID = b.AgentID
			}
			if agentID != b.AgentID {
				allowed := false
				for _, v := range b.AllowedAgentIDs {
					if v == agentID {
						allowed = true
					}
				}
				if !allowed {
					return core.AgentConfig{}, core.NotFound()
				}
			}
			for _, a := range t.Agents {
				if a.ID != agentID {
					continue
				}
				for _, m := range t.Models {
					if m.ID != a.ModelProfileID {
						continue
					}
					resolved := core.AgentConfig{TenantID: t.ID, AgentID: a.ID, BindingID: b.ID, SystemPrompt: a.SystemPrompt, Model: m, MaxSteps: a.MaxSteps, MaxAttempts: a.MaxAttempts, MaxRunSeconds: a.MaxRunSeconds}
					raw, _ := json.Marshal(resolved)
					sum := sha256.Sum256(raw)
					resolved.Version = hex.EncodeToString(sum[:])
					return resolved, nil
				}
			}
		}
	}
	return core.AgentConfig{}, core.NotFound()
}
func (c *Config) DSN() (string, error) {
	v := strings.TrimSpace(os.Getenv(c.Database.DSNEnv))
	if v == "" {
		return "", fmt.Errorf("database environment reference is unset")
	}
	return v, nil
}
