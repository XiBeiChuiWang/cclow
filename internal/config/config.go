package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type AccessKey struct {
	Purpose           string   `json:"purpose,omitempty"`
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
	ProcessToolIDs        []string           `json:"process_tool_ids,omitempty"`
	EnvironmentID         string             `json:"environment_id,omitempty"`
	CLIBindingIDs         []string           `json:"cli_binding_ids,omitempty"`
	MCPServerIDs          []string           `json:"mcp_server_ids,omitempty"`
	KnowledgeSourceIDs    []string           `json:"knowledge_source_ids,omitempty"`
	Context               core.ContextPolicy `json:"context,omitempty"`
	SummaryModelProfileID string             `json:"summary_model_profile_id,omitempty"`
	SkillNames            []string           `json:"skill_names,omitempty"`
	ID                    string             `json:"id"`
	ModelProfileID        string             `json:"model_profile_id"`
	SystemPrompt          string             `json:"system_prompt"`
	MaxSteps              int                `json:"max_steps,omitempty"`
	MaxAttempts           int                `json:"max_attempts,omitempty"`
	MaxRunSeconds         int                `json:"max_run_seconds,omitempty"`
}
type Binding struct {
	Disabled         bool                 `json:"disabled,omitempty"`
	Webhook          *core.WebhookIngress `json:"webhook,omitempty"`
	Feishu           *core.FeishuConfig   `json:"feishu,omitempty"`
	AllowedOutputIDs []string             `json:"allowed_output_ids,omitempty"`
	DefaultOutputID  string               `json:"default_output_id,omitempty"`
	ID               string               `json:"id"`
	Kind             string               `json:"kind"`
	AgentID          string               `json:"agent_id"`
	AllowedAgentIDs  []string             `json:"allowed_agent_ids,omitempty"`
}
type Tenant struct {
	Limits                core.TenantLimits      `json:"limits,omitempty"`
	DefaultMaxSteps       int                    `json:"default_max_steps,omitempty"`
	DefaultMaxAttempts    int                    `json:"default_max_attempts,omitempty"`
	DefaultMaxRunSeconds  int                    `json:"default_max_run_seconds,omitempty"`
	DefaultContext        core.ContextPolicy     `json:"default_context,omitempty"`
	ProcessTools          []core.ProcessTool     `json:"process_tools,omitempty"`
	Enabled               *bool                  `json:"enabled,omitempty"`
	Name                  string                 `json:"name,omitempty"`
	Description           string                 `json:"description,omitempty"`
	DefaultModelProfileID string                 `json:"default_model_profile_id,omitempty"`
	Environments          []EnvironmentProfile   `json:"environments,omitempty"`
	CLIBindings           []CLIBinding           `json:"cli_bindings,omitempty"`
	WebhookEndpoints      []core.WebhookEndpoint `json:"webhook_endpoints,omitempty"`
	MCPServers            []core.MCPServer       `json:"mcp_servers,omitempty"`
	KnowledgeSources      []core.KnowledgeSource `json:"knowledge_sources,omitempty"`
	Skills                []core.SkillSource     `json:"skills,omitempty"`
	SkillPackages         []core.SkillPackage    `json:"-"`
	Execution             *core.ExecutionConfig  `json:"execution,omitempty"`
	ID                    string                 `json:"id"`
	Models                []core.ModelConfig     `json:"models"`
	Agents                []Agent                `json:"agents"`
	Bindings              []Binding              `json:"bindings"`
}
type Config struct {
	Limits         core.RuntimeLimits      `json:"limits,omitempty"`
	CORSOrigins    []string                `json:"cors_origins,omitempty"`
	Source         func() (*Config, error) `json:"-"`
	PlatformKeyEnv string                  `json:"platform_key_env,omitempty"`
	MasterKeyEnv   string                  `json:"master_key_env,omitempty"`
	BuiltinSkills  []core.SkillSource      `json:"builtin_skills,omitempty"`
	skillsPrepared bool
	Environment    Environment `json:"environment,omitempty"`
	Listen         string      `json:"listen,omitempty"`
	Database       Database    `json:"database"`
	MaxActive      int         `json:"max_active,omitempty"`
	PollMillis     int         `json:"poll_millis,omitempty"`
	Tenants        []Tenant    `json:"tenants"`
	AccessKeys     []AccessKey `json:"access_keys"`
}

func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open configuration: %w", err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 {
		return nil, fmt.Errorf("configuration is unreadable or too large")
	}
	return Parse(raw)
}
func Parse(raw []byte) (*Config, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	var err error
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
	if c.Limits.MaxActiveRuns == 0 {
		c.Limits.MaxActiveRuns = c.MaxActive
	}
	c.Limits = c.Limits.WithDefaults()
	if e := c.Limits.Validate(); e != nil {
		return nil, e
	}
	if len(c.CORSOrigins) > 32 {
		return nil, fmt.Errorf("too many CORS origins")
	}
	for _, origin := range c.CORSOrigins {
		u, e := url.Parse(origin)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "https" && u.Scheme != "http") {
			return nil, fmt.Errorf("CORS requires exact HTTP(S) origins")
		}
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
		if _, e := t.Limits.Effective(c.Limits); e != nil {
			return nil, e
		}
		models := map[string]bool{}
		for mi := range t.Models {
			m := &t.Models[mi]
			if !validID(m.ID) || models[m.ID] || m.ModelID == "" || !validSecretRef(m.APIKeyEnv) || c.deploymentReferences()[m.APIKeyEnv] {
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
		if t.DefaultModelProfileID != "" && !models[t.DefaultModelProfileID] {
			return nil, fmt.Errorf("unknown tenant default model")
		}
		if t.DefaultMaxSteps < 0 || t.DefaultMaxSteps > 1000 || t.DefaultMaxAttempts < 0 || t.DefaultMaxAttempts > 10 || t.DefaultMaxRunSeconds < 0 || t.DefaultMaxRunSeconds > 86400 {
			return nil, fmt.Errorf("invalid tenant default budgets")
		}
		agents := map[string]bool{}
		for ai := range t.Agents {
			a := &t.Agents[ai]
			if a.ModelProfileID == "" {
				a.ModelProfileID = t.DefaultModelProfileID
			}
			if a.Context == (core.ContextPolicy{}) {
				a.Context = t.DefaultContext
			}
			if !validID(a.ID) || agents[a.ID] || !models[a.ModelProfileID] {
				return nil, fmt.Errorf("invalid agent or model reference")
			}
			if a.SummaryModelProfileID != "" && !models[a.SummaryModelProfileID] {
				return nil, fmt.Errorf("unknown summary model reference")
			}
			for _, m := range t.Models {
				if m.ID == a.ModelProfileID {
					var err error
					a.Context, err = a.Context.Normalize(m)
					if err != nil {
						return nil, err
					}
					break
				}
			}
			agents[a.ID] = true
			if a.MaxSteps == 0 {
				a.MaxSteps = t.DefaultMaxSteps
				if a.MaxSteps == 0 {
					a.MaxSteps = 24
				}
			}
			if a.MaxAttempts == 0 {
				a.MaxAttempts = t.DefaultMaxAttempts
				if a.MaxAttempts == 0 {
					a.MaxAttempts = 3
				}
			}
			if a.MaxRunSeconds == 0 {
				a.MaxRunSeconds = t.DefaultMaxRunSeconds
				if a.MaxRunSeconds == 0 {
					a.MaxRunSeconds = 600
				}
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
			if b.Kind != "api" && b.Kind != "webhook" && b.Kind != "feishu" {
				return nil, fmt.Errorf("unsupported binding kind")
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
	if err := c.validateProcesses(); err != nil {
		return nil, err
	}
	if err := c.validateExecution(); err != nil {
		return nil, err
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
	if c.Source != nil {
		live, e := c.Source()
		if e != nil {
			return core.AgentConfig{}, e
		}
		return live.Resolve(tenantID, bindingID, agentID)
	}
	for _, t := range c.Tenants {
		if t.ID != tenantID || t.Enabled != nil && !*t.Enabled {
			continue
		}
		for _, b := range t.Bindings {
			if b.ID != bindingID || b.Disabled {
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
					packages, e := c.resolveSkills(t, a)
					if e != nil {
						return core.AgentConfig{}, e
					}
					policy, e := a.Context.Normalize(m)
					if e != nil {
						return core.AgentConfig{}, e
					}
					var summaryModel *core.ModelConfig
					if a.SummaryModelProfileID != "" {
						for _, candidate := range t.Models {
							if candidate.ID == a.SummaryModelProfileID {
								copy := candidate
								summaryModel = &copy
								break
							}
						}
						if summaryModel == nil {
							return core.AgentConfig{}, fmt.Errorf("unknown summary model reference")
						}
					}
					execution, err := c.resolveExecution(t, a)
					if err != nil {
						return core.AgentConfig{}, err
					}
					processes, err := resolveProcesses(t, a)
					if err != nil {
						return core.AgentConfig{}, err
					}
					resolved := core.AgentConfig{ProcessTools: processes, CLICommands: resolveCLICommands(t, a), BindingKind: b.Kind, Feishu: b.Feishu, Outputs: selectedOutputs(t, b), DefaultOutputID: b.DefaultOutputID, MCPServers: selectMCP(t.MCPServers, a.MCPServerIDs), KnowledgeSources: selectKnowledge(t.KnowledgeSources, a.KnowledgeSourceIDs), Context: policy, SummaryModel: summaryModel, Skills: packages, Execution: execution, TenantID: t.ID, AgentID: a.ID, BindingID: b.ID, SystemPrompt: a.SystemPrompt, Model: m, MaxSteps: a.MaxSteps, MaxAttempts: a.MaxAttempts, MaxRunSeconds: a.MaxRunSeconds}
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

type Environment struct {
	DataRoot     string `json:"data_root,omitempty"`
	DockerSocket string `json:"docker_socket,omitempty"`
}

func (c *Config) validateExecution() error {
	if e := c.validateChannels(); e != nil {
		return e
	}
	if e := c.validateExtensions(); e != nil {
		return e
	}
	reserved := c.deploymentReferences()
	for _, key := range c.AccessKeys {
		reserved[key.KeyEnv] = true
	}
	for _, t := range c.Tenants {
		for _, m := range t.Models {
			if !strings.HasPrefix(m.APIKeyEnv, "secret:") {
				reserved[m.APIKeyEnv] = true
			}
		}
		for _, e := range t.WebhookEndpoints {
			if !strings.HasPrefix(e.SigningKeyEnv, "secret:") {
				reserved[e.SigningKeyEnv] = true
			}
		}
		for _, b := range t.Bindings {
			if b.Webhook != nil {
				for _, ref := range b.Webhook.Keys {
					if !strings.HasPrefix(ref, "secret:") {
						reserved[ref] = true
					}
				}
			}
			if b.Feishu != nil {
				if !strings.HasPrefix(b.Feishu.AppSecretEnv, "secret:") {
					reserved[b.Feishu.AppSecretEnv] = true
				}
				if !strings.HasPrefix(b.Feishu.VerificationTokenEnv, "secret:") {
					reserved[b.Feishu.VerificationTokenEnv] = true
				}
				if !strings.HasPrefix(b.Feishu.EncryptKeyEnv, "secret:") {
					reserved[b.Feishu.EncryptKeyEnv] = true
				}
			}
		}
	}
	if c.Environment.DataRoot == "" {
		c.Environment.DataRoot = "./data"
	}
	if c.Environment.DockerSocket == "" {
		c.Environment.DockerSocket = "/var/run/docker.sock"
	}
	if !filepath.IsAbs(c.Environment.DockerSocket) {
		return fmt.Errorf("Docker socket must be absolute")
	}
	for i := range c.Tenants {
		limits, _ := c.Tenants[i].Limits.Effective(c.Limits)
		policies := []*core.ExecutionConfig{c.Tenants[i].Execution}
		for j := range c.Tenants[i].Environments {
			policies = append(policies, &c.Tenants[i].Environments[j].ExecutionConfig)
		}
		for _, a := range c.Tenants[i].Agents {
			x, e := c.resolveExecution(c.Tenants[i], a)
			if e != nil {
				return e
			}
			if x != nil {
				policies = append(policies, x)
			}
		}
		for _, cli := range c.Tenants[i].CLIBindings {
			environment, e := environmentProfile(c.Tenants[i], cli.EnvironmentID)
			if e != nil {
				return e
			}
			raw, _ := json.Marshal(environment)
			copy := new(core.ExecutionConfig)
			json.Unmarshal(raw, copy)
			copy.CLIEnv = cli.EnvRefs
			copy.CLIMounts = cli.Mounts
			policies = append(policies, copy)
		}
		for _, s := range c.Tenants[i].MCPServers {
			policies = append(policies, s.Execution)
		}
		for _, x := range policies {
			if x == nil {
				continue
			}
			_, digest, ok := strings.Cut(x.Image, "@sha256:")
			decoded, err := hex.DecodeString(digest)
			if !ok || err != nil || len(decoded) != 32 || strings.ContainsAny(x.Image, " \t\r\n") {
				return fmt.Errorf("execution image must be pinned by sha256 digest")
			}
			if x.Network == "" {
				x.Network = "none"
			}
			if x.Network == "host" || !validID(x.Network) {
				return fmt.Errorf("execution network must be none, bridge or an isolated named network")
			}
			if x.UID == 0 {
				x.UID = os.Getuid()
				if x.UID == 0 {
					x.UID = 1000
				}
			}
			if x.GID == 0 {
				x.GID = os.Getgid()
			}
			if x.MemoryMiB == 0 {
				x.MemoryMiB = 256
			}
			if x.CPUMillis == 0 {
				x.CPUMillis = 1000
			}
			if x.PIDs == 0 {
				x.PIDs = 64
			}
			if x.TimeoutSeconds == 0 {
				x.TimeoutSeconds = 120
			}
			if x.UID < 1 || x.GID < 0 || x.MemoryMiB < 32 || x.MemoryMiB > 65536 || x.CPUMillis < 100 || x.CPUMillis > 64000 || x.PIDs < 8 || x.PIDs > 4096 || x.TimeoutSeconds < 1 || x.TimeoutSeconds > 86400 {
				return fmt.Errorf("invalid execution resource limits")
			}
			if !limits.AllowsEnvironment(x) {
				return fmt.Errorf("environment exceeds tenant resource ceiling")
			}
			for name, ref := range x.CLIEnv {
				if !validEnvName(name) || !validSecretRef(ref) || reserved[ref] {
					return fmt.Errorf("CLI environment cannot reference platform or model secrets")
				}
			}
			for target, source := range x.CLIMounts {
				if !safeCLIPath(target) || !safeCLIPath(source) {
					return fmt.Errorf("CLI mounts must stay in managed tenant directory")
				}
			}
		}
	}
	return nil
}
func validEnvName(v string) bool {
	if v == "" {
		return false
	}
	for i, r := range v {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '_' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}
func safeCLIPath(v string) bool {
	if v == "" || filepath.IsAbs(v) || strings.ContainsRune(v, 0) {
		return false
	}
	for _, p := range strings.Split(filepath.ToSlash(v), "/") {
		if p == ".." || p == "." || p == "" {
			return false
		}
	}
	return true
}

func (c *Config) Current() (*Config, error) {
	if c.Source != nil {
		return c.Source()
	}
	return c, nil
}
func validSecretRef(v string) bool {
	if strings.HasPrefix(v, "secret:") {
		return validID(strings.TrimPrefix(v, "secret:"))
	}
	return validEnvName(v)
}
func ValidID(v string) bool { return validID(v) }
