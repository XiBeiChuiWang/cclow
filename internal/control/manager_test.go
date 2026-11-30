package control_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/application"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/model"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManagedModelSecretRotationAndIndependentSnapshot(t *testing.T) {
	ctx := core.WithCallScope(context.Background(), core.CallScope{RunID: "audit-run"})
	s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	t.Setenv("MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32)))
	t.Setenv("BOOTSTRAP_MODEL", "base")
	observed := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		observed = append(observed, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()
	cfg := &config.Config{Database: config.Database{DSNEnv: "DB"}, MasterKeyEnv: "MASTER", Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "base", Endpoint: server.URL, ModelID: "base", APIKeyEnv: "BOOTSTRAP_MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "base"}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	manager, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "manager"}
	secret, _, e := manager.Mutate(ctx, p, "secrets", "key", []byte(`{"purpose":"model","value":"first-value"}`), 0, false, "create-key", nil)
	if e != nil {
		t.Fatal(e)
	}
	modelJSON, _ := json.Marshal(core.ModelConfig{ID: "base", Endpoint: server.URL, Protocol: "openai_chat", ModelID: "managed", APIKeyEnv: "secret:key"})
	old, e := s.GetResource(ctx, "a", "model-profiles", "base")
	if e != nil {
		t.Fatal(e)
	}
	_, _, e = manager.Mutate(ctx, p, "model-profiles", "base", modelJSON, old.Version, false, "replace-model", nil)
	if e != nil {
		t.Fatal(e)
	}
	other, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	live, e := other.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	pinned, e := live.Resolve("a", "api", "")
	if e != nil || pinned.Model.ModelID != "managed" {
		t.Fatal(pinned, e)
	}
	client := model.New(nil).WithSecrets(manager.Secrets)
	request := core.ModelRequest{TenantID: "a", Config: pinned.Model, Messages: []core.ModelMessage{{Role: "user", Content: "hi"}}}
	if _, e = client.Generate(ctx, request, func(core.Delta) {}); e != nil {
		t.Fatal(e)
	}
	_, _, e = manager.Mutate(ctx, p, "secrets", "key", []byte(`{"purpose":"model","value":"second-value"}`), secret.Version, false, "rotate-key", nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = client.Generate(ctx, request, func(core.Delta) {}); e != nil {
		t.Fatal(e)
	}
	uses, e := s.SecretUses(ctx, "a")
	if e != nil || len(uses) != 2 || uses[0].Version != uses[1].Version {
		t.Fatal("credential versions were not recorded", uses, e)
	}
	if strings.Join(observed, ",") != "Bearer first-value,Bearer first-value" {
		t.Fatal("queued configuration changed its pinned credential", observed)
	}

	// A fresh resolver (including a process restart) selects the rotated revision,
	// while the already admitted snapshot remains usable.
	restarted, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	fresh, e := restarted.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	latest, e := fresh.Resolve("a", "api", "")
	if e != nil {
		t.Fatal(e)
	}
	request.Config = latest.Model
	if _, e = client.Generate(ctx, request, func(core.Delta) {}); e != nil {
		t.Fatal(e)
	}
	if observed[len(observed)-1] != "Bearer second-value" {
		t.Fatal("new Run did not use rotated credential")
	}
	history, e := s.ListResourceRevisions(ctx, "a", "secrets", "key")
	raw, _ := json.Marshal(history)
	if e != nil || bytes.Contains(raw, []byte("value")) {
		t.Fatal("revision leaked private values", string(raw), e)
	}
}

func TestConfigurationSnapshotSurvivesQueuedRunAndRestart(t *testing.T) {
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.Migrate(t.Context())
	t.Setenv("MODEL", "snapshot-fixture-key")
	t.Setenv("SNAPSHOT_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	cfg := &config.Config{MasterKeyEnv: "SNAPSHOT_MASTER", Database: config.Database{DSNEnv: "DB"}, Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "base", Endpoint: "http://model.local", ModelID: "old", APIKeyEnv: "MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "base"}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	skillPath := t.TempDir()
	if e = os.WriteFile(filepath.Join(skillPath, "SKILL.md"), []byte("---\nname: guide\ndescription: Guide skill\n---\nRead the guide"), 0600); e != nil {
		t.Fatal(e)
	}
	cfg.Tenants[0].Skills = []core.SkillSource{{Path: skillPath}}
	cfg.Tenants[0].DefaultMaxSteps = 31
	cfg.Tenants[0].DefaultModelProfileID = "base"
	cfg.Tenants[0].Agents[0].ModelProfileID = ""
	m, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	live, e := m.Snapshot(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	old, e := live.Resolve("a", "api", "")
	if e != nil {
		t.Fatal(e)
	}
	if old.MaxSteps != 31 || len(old.Skills) != 1 {
		t.Fatal("tenant defaults or Skill bootstrap lost", old)
	}
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "app"}
	def := core.ScheduleDefinition{ID: "retain-binding", Trigger: core.ScheduleTrigger{Type: "interval", IntervalSeconds: 60}, BindingID: "api", AgentID: "agent", Enabled: true, InputTemplate: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "scheduled"}}}}
	if _, _, e = s.CreateSchedule(t.Context(), p, def, "schedule-create", old, false, time.Now()); e != nil {
		t.Fatal(e)
	}
	binding, _ := s.GetResource(t.Context(), "a", "channel-bindings", "api")
	if _, _, e = m.Mutate(t.Context(), p, "channel-bindings", "api", binding.Body, binding.Version, true, "retire-binding", nil); core.AsError(e).HTTPStatus != 409 {
		t.Fatal("schedule target retired", e)
	}

	conv, _, e := s.CreateConversation(t.Context(), p, core.CreateConversation{BindingID: "api", AgentID: "agent"}, "conv")
	if e != nil {
		t.Fatal(e)
	}
	_, _, e = s.SubmitRun(t.Context(), p, conv.ID, core.CreateRun{SourceRequestID: "one", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "question"}}}}, "run", old)
	if e != nil {
		t.Fatal(e)
	}
	record, _ := s.GetResource(t.Context(), "a", "model-profiles", "base")
	raw := bytes.Replace(record.Body, []byte(`"old"`), []byte(`"new"`), 1)
	if _, _, e = m.Mutate(t.Context(), p, "model-profiles", "base", raw, record.Version, false, "update", nil); e != nil {
		t.Fatal(e)
	}
	restarted, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	live, e = restarted.Snapshot(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	current, e := live.Resolve("a", "api", "")
	if e != nil || current.Model.ModelID != "new" {
		t.Fatal(current, e)
	}
	claim, e := s.Claim(t.Context(), "worker", time.Second)
	if e != nil || claim == nil || claim.Config.Model.ModelID != "old" {
		t.Fatal("queued configuration changed", claim, e)
	}
}

func TestBootstrapEnvironmentModelCredentialIsPinnedAcrossRestart(t *testing.T) {
	ctx := context.Background()
	s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PIN_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{37}, 32)))
	t.Setenv("PIN_BOOT_MODEL", "first-bootstrap-credential")
	cfg := &config.Config{Database: config.Database{DSNEnv: "DB"}, AdminKeyEnv: "PIN_ADMIN", MasterKeyEnv: "PIN_MASTER", Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "m", Endpoint: "https://model.example", ModelID: "fixture", APIKeyEnv: "PIN_BOOT_MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelRef: &core.ModelRef{Scope: "project", ID: "m"}}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}}}}}
	manager, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	snapshot, e := manager.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	old, e := snapshot.Resolve("a", "api", "")
	if e != nil {
		t.Fatal(e)
	}
	if old.Model.CredentialRef == nil || old.Model.CredentialRef.Version == "" || old.Model.APIKeyEnv != "" {
		t.Fatal("environment credential was not converted to a durable version reference")
	}
	t.Setenv("PIN_BOOT_MODEL", "second-bootstrap-credential")
	restarted, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	snapshot, e = restarted.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	fresh, e := snapshot.Resolve("a", "api", "")
	if e != nil {
		t.Fatal(e)
	}
	oldKey, e := restarted.Secrets.ResolveSecret(ctx, "a", "model", old.Model.CredentialReference())
	if e != nil {
		t.Fatal(e)
	}
	newKey, e := restarted.Secrets.ResolveSecret(ctx, "a", "model", fresh.Model.CredentialReference())
	if e != nil {
		t.Fatal(e)
	}
	if oldKey.Value != "first-bootstrap-credential" || newKey.Value != "second-bootstrap-credential" || oldKey.Version == newKey.Version {
		t.Fatal("restart changed the queued credential or failed to rotate new admission")
	}
	raw, _ := json.Marshal(fresh)
	if bytes.Contains(raw, []byte("bootstrap-credential")) {
		t.Fatal("plaintext credential entered configuration snapshot")
	}
}

func TestBootstrapCredentialImportDoesNotHideReservedEnvironmentReference(t *testing.T) {
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	t.Setenv("RESERVED_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{31}, 32)))
	cfg := &config.Config{Database: config.Database{DSNEnv: "DB"}, AdminKeyEnv: "ADMIN", MasterKeyEnv: "RESERVED_MASTER", Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "m", Endpoint: "https://model.example", ModelID: "fixture", APIKeyEnv: "RESERVED_MASTER"}}}}}
	if _, e = control.New(t.Context(), s, cfg); e == nil {
		t.Fatal("reserved master key was accepted as a model credential")
	}
}

func TestBootstrapPublicModelsArePersisted(t *testing.T) {
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PUBLIC_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{29}, 32)))
	cfg := &config.Config{Database: config.Database{DSNEnv: "DB"}, AdminKeyEnv: "ADMIN", MasterKeyEnv: "PUBLIC_MASTER", Tenants: []config.Tenant{{ID: "a"}}}
	manager, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	p := core.Principal{SubjectType: "admin", SubjectID: "admin"}
	if _, _, e = manager.PlatformMutate(t.Context(), p, "secrets", "vendor", []byte(`{"purpose":"model","value":"fixture"}`), 0, false, "public-key", nil); e != nil {
		t.Fatal(e)
	}
	cfg.PlatformModels = []core.ModelConfig{{ID: "shared", Endpoint: "https://model.example", ModelID: "fixture", CredentialRef: &core.SecretRef{Scope: "platform", ID: "vendor"}}}
	manager, e = control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	models, e := manager.AvailableModels(t.Context(), "a")
	if e != nil || len(models) != 1 || models[0].Scope != "platform" || models[0].ID != "shared" {
		t.Fatal("bootstrap public model disappeared", e, models)
	}
}

func TestMissingBootstrapCredentialCannotAdmitQueuedRunAcrossRestart(t *testing.T) {
	ctx := t.Context()
	s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	t.Setenv("MISSING_BOOTSTRAP", "")
	t.Setenv("MISSING_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32)))
	cfg := &config.Config{AdminKeyEnv: "MISSING_ADMIN", MasterKeyEnv: "MISSING_MASTER", Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "model", Protocol: "openai_chat", Endpoint: "http://unused.invalid", ModelID: "model", APIKeyEnv: "MISSING_BOOTSTRAP"}}, Agents: []config.Agent{{ID: "agent", ModelRef: &core.ModelRef{Scope: "project", ID: "model"}}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}}}}}
	manager, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	cfg.Source = manager.Source
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "web"}
	conv, _, e := s.CreateConversation(ctx, p, core.CreateConversation{AgentID: "agent", BindingID: "api"}, "conv")
	if e != nil {
		t.Fatal(e)
	}
	app := application.Runtime{Store: s, Config: cfg}
	command := core.CreateRun{SourceRequestID: "pending", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "do not borrow a later key"}}}}
	if _, _, e = app.Submit(ctx, p, conv.ID, command, "pending"); core.AsError(e).Code != "MODEL_CREDENTIAL_UNAVAILABLE" {
		t.Fatalf("missing credential admitted an unpinned Run: %v", e)
	}
	page, e := s.ListRuns(ctx, "a", core.ListOptions{})
	if e != nil || len(page.Items) != 0 {
		t.Fatal("failed admission wrote queued work", page, e)
	}
	t.Setenv("MISSING_BOOTSTRAP", "new-after-restart")
	restarted, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	cfg.Source = restarted.Source
	run, _, e := app.Submit(ctx, p, conv.ID, command, "pending")
	if e != nil {
		t.Fatal(e)
	}
	claim, e := s.Claim(ctx, "inspect", time.Second)
	if e != nil || claim == nil || claim.Run.ID != run.ID || claim.Config.Model.CredentialRef == nil || claim.Config.Model.CredentialRef.Version == "" {
		t.Fatal("new admission did not pin credential", claim, e)
	}
	// An administrator may still use a registered bootstrap environment reference;
	// the new model version must reuse its already imported immutable secret.
	old, e := restarted.Get(ctx, "a", "model-profiles", "model")
	if e != nil {
		t.Fatal(e)
	}
	_, _, e = restarted.Mutate(ctx, p, "model-profiles", "model", []byte(`{"id":"model","protocol":"openai_chat","endpoint":"http://unused.invalid","model_id":"model","api_key_env":"MISSING_BOOTSTRAP"}`), old.Version, false, "legacy-env-reference", nil)
	if e != nil {
		t.Fatal(e)
	}
	if resolved, e := cfg.Resolve("a", "api", "agent"); e != nil || resolved.Model.CredentialRef == nil || resolved.Model.CredentialRef.Version == "" {
		t.Fatal("registered environment reference lost its imported version", resolved, e)
	}
}
