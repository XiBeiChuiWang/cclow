// Package control manages immutable tenant configuration and write-only secrets.
package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Manager struct {
	CLIMonitor  *environment.CLIMonitor
	CLIAuthHTTP *http.Client
	authInputs  sync.Map
	// OnStop retires idle adapter sessions after the durable stop has committed. Set before serving.
	OnStop  func(string)
	Store   *storemysql.Store
	Vault   *secret.Vault
	Secrets *secret.Resolver
	base    []byte
	allowed map[string]bool
}

var collections = map[string]string{"model-profiles": "models", "environments": "environments", "cli-bindings": "cli_bindings", "skills": "skills", "mcp-servers": "mcp_servers", "knowledge-sources": "knowledge_sources", "agents": "agents", "channel-bindings": "bindings", "webhook-endpoints": "webhook_endpoints", "process-tools": "process_tools"}

func (m *Manager) AllowEnv(tenant, purpose, ref string) bool {
	return m.allowed[tenant+"\x00"+purpose+"\x00"+ref]
}
func New(ctx context.Context, s *storemysql.Store, cfg *config.Config) (*Manager, error) {
	for _, tenant := range cfg.Tenants {
		for _, profile := range tenant.Models {
			if profile.APIKeyEnv != "" && cfg.IsDeploymentReference(profile.APIKeyEnv) {
				return nil, core.Invalid("INVALID_SECRET_REFERENCE", "deployment credentials cannot be used as model credentials")
			}
		}
	}
	raw, e := json.Marshal(cfg)
	if e != nil {
		return nil, e
	}
	m := &Manager{Store: s, base: raw, allowed: map[string]bool{}, CLIMonitor: environment.NewCLIMonitor(environment.Options{DataRoot: cfg.Environment.DataRoot, Socket: cfg.Environment.DockerSocket})}
	if cfg.MasterKeyEnv != "" {
		key, e := base64.StdEncoding.DecodeString(os.Getenv(cfg.MasterKeyEnv))
		if e != nil {
			return nil, fmt.Errorf("master key must be base64-encoded 32 bytes")
		}
		m.Vault, e = secret.New(key)
		if e != nil {
			return nil, e
		}
	}
	for _, t := range cfg.Tenants {
		for _, model := range t.Models {
			m.allow(t.ID, "model", model.APIKeyEnv)
		}
		if t.Execution != nil {
			for _, r := range t.Execution.CLIEnv {
				m.allow(t.ID, "cli", r)
			}
		}
		for _, server := range t.MCPServers {
			m.allow(t.ID, "mcp", server.BearerTokenEnv)
			if server.Execution != nil {
				for _, r := range server.Execution.CLIEnv {
					m.allow(t.ID, "cli", r)
				}
			}
		}
		for _, profile := range t.Environments {
			for _, ref := range profile.CLIEnv {
				m.allow(t.ID, "cli", ref)
			}
		}
		for _, cli := range t.CLIBindings {
			for _, ref := range cli.EnvRefs {
				m.allow(t.ID, "cli", ref)
			}
		}
		for _, source := range t.KnowledgeSources {
			m.allow(t.ID, "retrieval", source.APIKeyEnv)
		}
		for _, endpoint := range t.WebhookEndpoints {
			m.allow(t.ID, "webhook", endpoint.SigningKeyEnv)
		}
		for _, b := range t.Bindings {
			if b.Webhook != nil {
				for _, r := range b.Webhook.Keys {
					m.allow(t.ID, "webhook", r)
				}
			}
			if b.Feishu != nil {
				for _, r := range []string{b.Feishu.AppSecretEnv, b.Feishu.VerificationTokenEnv, b.Feishu.EncryptKeyEnv} {
					m.allow(t.ID, "channel", r)
				}
			}
		}
		traw, _ := json.Marshal(t)
		var data map[string]json.RawMessage
		json.Unmarshal(traw, &data)
		meta := map[string]any{"id": t.ID, "enabled": true}
		for _, k := range []string{"name", "description", "enabled", "default_model_profile_id", "default_max_steps", "default_max_attempts", "default_max_run_seconds", "default_context", "limits"} {
			if v, ok := data[k]; ok {
				meta[k] = v
			}
		}
		body, _ := json.Marshal(meta)
		if e = m.seed(ctx, t.ID, "tenant", t.ID, body); e != nil {
			return nil, e
		}
		for kind, field := range collections {
			var all []json.RawMessage
			json.Unmarshal(data[field], &all)
			for i, body := range all {
				var x map[string]any
				json.Unmarshal(body, &x)
				id, _ := x["id"].(string)
				if id == "" {
					id, _ = x["alias"].(string)
					if id == "" {
						id = fmt.Sprintf("bootstrap_%d", i)
					}
					x["id"] = id
					body, _ = json.Marshal(x)
				}
				if e = m.seed(ctx, t.ID, kind, id, body); e != nil {
					return nil, e
				}
			}
		}
		if t.Execution != nil {
			body, _ := json.Marshal(t.Execution)
			var data map[string]any
			json.Unmarshal(body, &data)
			data["id"] = "default"
			body, _ = json.Marshal(data)
			if e = m.seed(ctx, t.ID, "environments", "default", body); e != nil {
				return nil, e
			}
		}
	}
	for _, profile := range cfg.PlatformModels {
		if _, e = m.Store.GetPlatformResource(ctx, "model-profiles", profile.ID); core.AsError(e).HTTPStatus == 404 {
			if _, _, e = m.Store.MutatePlatformResource(ctx, core.Principal{SubjectType: "admin", SubjectID: "bootstrap"}, core.ResourceMutation{Kind: "model-profiles", ID: profile.ID, Body: j(profile), Key: "bootstrap"}, nil); e != nil {
				return nil, e
			}
		} else if e != nil {
			return nil, e
		}
	}
	if e = m.importBootstrapModelCredentials(ctx); e != nil {
		return nil, e
	}
	if e = m.migrateModelReferences(ctx); e != nil {
		return nil, e
	}
	m.Secrets = secret.NewResolver(s, m.Vault, m.AllowEnv)
	return m, nil
}
func (m *Manager) allow(tenant, purpose, ref string) {
	if ref != "" && !strings.HasPrefix(ref, "secret:") {
		m.allowed[tenant+"\x00"+purpose+"\x00"+ref] = true
	}
}
func (m *Manager) seed(ctx context.Context, tenant, kind, id string, body []byte) error {
	if _, e := m.Store.GetResource(ctx, tenant, kind, id); e == nil {
		return nil
	} else if core.AsError(e).HTTPStatus != 404 {
		return e
	}
	_, _, e := m.Store.MutateResource(ctx, core.Principal{TenantID: tenant, SubjectType: "platform", SubjectID: "bootstrap"}, core.ResourceMutation{Kind: kind, ID: id, Body: body, Key: "bootstrap"})
	if core.AsError(e).Code == "RESOURCE_EXISTS" {
		return nil
	}
	return e
}
func (m *Manager) Snapshot(ctx context.Context) (*config.Config, error) {
	projects, platform, e := m.Store.ConfigurationSnapshot(ctx)
	if e != nil {
		return nil, e
	}
	resolved, e := m.composeWithPlatform(projects, platform)
	if e == nil {
		resolved.RequireModelCredentialVersions = true
	}
	return resolved, e
}
func (m *Manager) compose(all map[string][]core.ControlResource) (*config.Config, error) {
	platform, e := m.Store.ListPlatformResources(context.Background())
	if e != nil {
		return nil, e
	}
	return m.composeWithPlatform(all, platform)
}
func (m *Manager) composeWithPlatform(all map[string][]core.ControlResource, platform []core.ControlResource) (*config.Config, error) {
	var root map[string]json.RawMessage
	if e := json.Unmarshal(m.base, &root); e != nil {
		return nil, e
	}
	var tenants []map[string]json.RawMessage
	json.Unmarshal(root["tenants"], &tenants)
	index := map[string]map[string]json.RawMessage{}
	for _, t := range tenants {
		var id string
		json.Unmarshal(t["id"], &id)
		index[id] = t
	}
	for tenant, resources := range all {
		t := index[tenant]
		if t == nil {
			t = map[string]json.RawMessage{"id": j(tenant)}
			index[tenant] = t
			tenants = append(tenants, t)
		}
		for _, field := range collections {
			t[field] = j([]any{})
		}
		for _, r := range resources {
			if r.Kind == "tenant" {
				var meta map[string]json.RawMessage
				json.Unmarshal(r.Body, &meta)
				for k, v := range meta {
					t[k] = v
				}
				continue
			}
			field, ok := collections[r.Kind]
			if !ok {
				continue
			}
			var list []map[string]json.RawMessage
			json.Unmarshal(t[field], &list)
			out := []map[string]json.RawMessage{}
			for _, x := range list {
				var id string
				json.Unmarshal(x["id"], &id)
				if id != r.ID {
					out = append(out, x)
				}
			}
			if !r.Retired {
				var x map[string]json.RawMessage
				json.Unmarshal(r.Body, &x)
				if r.Kind == "skills" {
					var source core.SkillSource
					if e := json.Unmarshal(r.Body, &source); e != nil {
						return nil, e
					}
					source, e := m.resolveSkillSource(context.Background(), source)
					if e != nil {
						return nil, e
					}
					x = map[string]json.RawMessage{}
					json.Unmarshal(j(source), &x)
				}
				out = append(out, x)
			}
			t[field] = j(out)
			if r.Kind == "environments" && r.ID == "default" {
				if r.Retired {
					delete(t, "execution")
				} else {
					var x map[string]json.RawMessage
					json.Unmarshal(r.Body, &x)
					delete(x, "id")
					t["execution"] = j(x)
				}
			}
		}
	}
	versions := map[string]string{}
	secretVersions := map[string]string{}
	for tenant, resources := range all {
		for _, r := range resources {
			if r.Retired {
				continue
			}
			if r.Kind == "secrets" {
				secretVersions[config.ModelVersionKey(tenant, core.ModelRef{Scope: core.ScopeProject, ID: r.ID})] = r.RevisionID
			}
			if r.Kind == "model-profiles" {
				versions[config.ModelVersionKey(tenant, core.ModelRef{Scope: core.ScopeProject, ID: r.ID})] = r.RevisionID
			}
		}
	}
	var public []core.ModelConfig
	for _, r := range platform {
		if r.Retired {
			continue
		}
		if r.Kind == "secrets" {
			secretVersions[config.ModelVersionKey("", core.ModelRef{Scope: core.ScopePlatform, ID: r.ID})] = r.RevisionID
		}
		if r.Kind == "model-profiles" {
			var profile core.ModelConfig
			if e := json.Unmarshal(r.Body, &profile); e != nil {
				return nil, e
			}
			public = append(public, profile)
			versions[config.ModelVersionKey("", core.ModelRef{Scope: core.ScopePlatform, ID: r.ID})] = r.RevisionID
		}
	}
	pin := func(tenant string, model *core.ModelConfig) {
		if model.CredentialRef == nil && model.APIKeyEnv != "" && m.AllowEnv(tenant, "model", model.APIKeyEnv) {
			ref := core.SecretRef{Scope: core.ScopeProject, ID: bootstrapSecretID(tenant, model.APIKeyEnv)}
			if secretVersions[config.ModelVersionKey(tenant, core.ModelRef{Scope: ref.Scope, ID: ref.ID})] != "" {
				model.CredentialRef = &ref
				model.APIKeyEnv = ""
			}
		}
		if model.CredentialRef == nil {
			if ref, ok := core.ParseSecretReference(model.APIKeyEnv); ok {
				model.CredentialRef = &ref
				model.APIKeyEnv = ""
			}
		}
		if model.CredentialRef != nil {
			copy := *model.CredentialRef
			if copy.Version == "" {
				copy.Version = secretVersions[config.ModelVersionKey(tenant, core.ModelRef{Scope: copy.Scope, ID: copy.ID})]
			}
			model.CredentialRef = &copy
		}
	}
	for i := range public {
		pin("", &public[i])
	}
	for _, tenant := range tenants {
		var id string
		json.Unmarshal(tenant["id"], &id)
		var models []core.ModelConfig
		if e := json.Unmarshal(tenant["models"], &models); e != nil {
			return nil, e
		}
		for i := range models {
			pin(id, &models[i])
		}
		tenant["models"] = j(models)
	}
	root["platform_models"] = j(public)
	root["tenants"] = j(tenants)
	var database config.Database
	json.Unmarshal(root["database"], &database)
	if database.DSNEnv == "" {
		root["database"] = j(config.Database{DSNEnv: "__deployment_dsn"})
	}
	parsed, e := config.Parse(j(root))
	if e != nil {
		return nil, core.Invalid("INVALID_CONFIGURATION", e.Error())
	}
	parsed.ModelRevisions = versions
	if e = parsed.PrepareSkills(); e != nil {
		return nil, core.Invalid("INVALID_SKILL", "Skill resources could not be prepared")
	}
	if m.CLIMonitor != nil {
		parsed.FinalizeCLI = m.CLIMonitor.Pin
	}
	return parsed, nil
}
func j(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func Decode(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return core.Invalid("INVALID_CONFIGURATION", "invalid resource fields or values")
	}
	return nil
}
func ETag(r core.ControlResource) string { return fmt.Sprintf("\"v%d\"", r.Version) }
func (m *Manager) Get(ctx context.Context, tenant, kind, id string) (core.ControlResource, error) {
	r, e := m.Store.GetResource(ctx, tenant, kind, id)
	if e == nil && r.Retired {
		return r, core.NotFound()
	}
	return r, e
}
func (m *Manager) Mutate(ctx context.Context, p core.Principal, kind, id string, raw []byte, expected int64, retired bool, key string, requestHash []byte) (core.ControlResource, bool, error) {
	if len(requestHash) == 0 {
		sum := sha256.Sum256(j(struct {
			Body    json.RawMessage
			Version int64
			Retired bool
		}{raw, expected, retired}))
		requestHash = sum[:]
	}
	if len(requestHash) == 32 {
		cached, found, e := m.Store.LookupRequest(ctx, p, "control:"+kind+":"+id, key, requestHash)
		if e != nil {
			return core.ControlResource{}, false, e
		}
		if found {
			var r core.ControlResource
			e = json.Unmarshal(cached, &r)
			return r, true, e
		}
	}
	if len(raw) > 256<<10 {
		return core.ControlResource{}, false, core.Invalid("RESOURCE_TOO_LARGE", "configuration resource exceeds 256 KiB")
	}
	if !config.ValidID(id) {
		return core.ControlResource{}, false, core.Invalid("INVALID_ID", "resource ID is invalid")
	}
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return core.ControlResource{}, false, core.Invalid("INVALID_CONFIGURATION", "JSON resource object required")
	}
	value["id"] = j(id)
	var private []byte
	if kind == "secrets" {
		prepared, cipher, e := m.prepareSecret(ctx, core.ScopeProject, p.TenantID, id, value, expected)
		if e != nil {
			return core.ControlResource{}, false, e
		}
		if e = json.Unmarshal(prepared, &value); e != nil {
			return core.ControlResource{}, false, e
		}
		private = cipher
	}

	if kind == "skills" && !retired && len(value["pinned_content_version"]) > 0 {
		return core.ControlResource{}, false, core.Invalid("INVALID_SKILL", "pinned_content_version is managed by the platform")
	}
	var publicRef *core.PlatformSkillRef
	if kind == "skills" && !retired {
		if raw, ok := value["platform_ref"]; ok {
			if e := Decode(raw, &publicRef); e != nil {
				return core.ControlResource{}, false, e
			}
			if publicRef == nil {
				delete(value, "platform_ref")
			}
		}
	}
	if kind == "skills" && !retired && publicRef == nil {
		var path string
		json.Unmarshal(value["path"], &path)
		old, e := m.Store.GetResource(ctx, p.TenantID, kind, id)
		var previous struct {
			Path string `json:"path"`
		}
		if e == nil {
			json.Unmarshal(old.Body, &previous)
		}
		if path != previous.Path {
			managed, e := m.ManagedPath(p.TenantID, path)
			if e != nil {
				return core.ControlResource{}, false, e
			}
			value["path"] = j(managed)
		}
	}
	body := j(value)
	var defaultEnvironment json.RawMessage
	if kind == "tenant" && expected == 0 && !retired {
		var deployment config.Config
		if e := json.Unmarshal(m.base, &deployment); e != nil {
			return core.ControlResource{}, false, e
		}
		if slices.Contains(deployment.Environment.EnabledDrivers, "local") {
			defaultEnvironment = j(config.EnvironmentProfile{ID: "default", ExecutionConfig: core.ExecutionConfig{Driver: "local"}})
		}
	}
	result, replayed, e := m.Store.MutateResource(ctx, p, core.ResourceMutation{Kind: kind, ID: id, Body: body, Private: private, DefaultEnvironment: defaultEnvironment, ExpectedVersion: expected, Retired: retired, Key: key, RequestHash: requestHash, Validate: func(ctx context.Context, resources []core.ControlResource) error {
		if len(resources) > 1024 {
			return core.Invalid("RESOURCE_LIMIT", "at most 1024 managed resources per tenant")
		}
		if !retired {
			if publicRef != nil {
				if e := m.checkPublicSkillSelection(ctx, p.TenantID, id, *publicRef); e != nil {
					return e
				}
			}
			if e := m.validateResource(ctx, p.TenantID, kind, body, resources); e != nil {
				return e
			}
		}
		for _, r := range resources {
			if r.Retired {
				continue
			}
			if e := m.validateReferences(p.TenantID, r.Kind, r.Body, resources); e != nil {
				return e
			}
		}
		// Tenant lock serializes all dependency checks with mutation.
		all := map[string][]core.ControlResource{p.TenantID: resources}
		ids, e := m.Store.ControlTenantIDs(ctx)
		if e != nil {
			return e
		}
		for _, other := range ids {
			if other == p.TenantID {
				continue
			}
			records, e := m.Store.ListResources(ctx, other)
			if e != nil {
				return e
			}
			all[other] = records
		}
		snapshot, e := m.compose(all)
		if e == nil {
			targets, err := m.Store.ScheduleTargets(ctx, p.TenantID)
			if err != nil {
				return err
			}
			for _, schedule := range targets {
				valid := false
				for _, tenant := range snapshot.Tenants {
					if tenant.ID != p.TenantID {
						continue
					}
					for _, binding := range tenant.Bindings {
						if binding.ID != schedule.BindingID {
							continue
						}
						if binding.AgentID == schedule.AgentID {
							valid = true
						}
						for _, allowed := range binding.AllowedAgentIDs {
							if allowed == schedule.AgentID {
								valid = true
							}
						}
					}
				}
				if !valid {
					return core.Conflict("RESOURCE_IN_USE", "active schedule definition still references this Agent or binding")
				}
			}
		}
		if retired && e != nil {
			return core.Conflict("RESOURCE_IN_USE", "resource has active dependencies")
		}
		return e
	}})
	if e == nil && m.OnStop != nil && (kind == "tenant" || kind == "channel-bindings") {
		var b struct {
			Enabled  *bool `json:"enabled"`
			Disabled bool  `json:"disabled"`
		}
		json.Unmarshal(result.Body, &b)
		if retired || kind == "tenant" && b.Enabled != nil && !*b.Enabled || kind == "channel-bindings" && b.Disabled {
			m.OnStop(p.TenantID)
		}
	}
	return result, replayed, e
}
func validPurpose(v string) bool {
	switch v {
	case "model", "cli", "mcp", "retrieval", "channel", "webhook":
		return true
	}
	return false
}
func (m *Manager) ManagedPath(tenant, relative string) (string, error) {
	if relative == "" || filepath.IsAbs(relative) || strings.Contains(relative, "\\") || strings.ContainsRune(relative, 0) {
		return "", core.Invalid("INVALID_RESOURCE_PATH", "managed relative path required")
	}
	for _, p := range strings.Split(relative, "/") {
		if p == "" || p == "." || p == ".." {
			return "", core.Invalid("INVALID_RESOURCE_PATH", "managed relative path required")
		}
	}
	var base config.Config
	json.Unmarshal(m.base, &base)
	sum := sha256.Sum256([]byte(tenant))
	// Deployment data_root is trusted and may use a platform alias such as
	// macOS /var -> /private/var. Canonicalize only that root; managed child
	// directories and user-selected paths must still be free of symlinks.
	trustedRoot, e := filepath.EvalSymlinks(base.Environment.DataRoot)
	if e != nil {
		return "", core.Invalid("INVALID_RESOURCE_PATH", "managed data root must exist")
	}
	root, e := filepath.Abs(filepath.Join(trustedRoot, "tenant-resources", hex.EncodeToString(sum[:])))
	if e != nil {
		return "", e
	}
	path := filepath.Join(root, relative)
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil || resolved != path {
		return "", core.Invalid("INVALID_RESOURCE_PATH", "managed path must exist without symlinks")
	}
	return path, nil
}
func (m *Manager) Source() (*config.Config, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.Snapshot(ctx)
}
