package control_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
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
	cfg := &config.Config{Database: config.Database{DSNEnv: "DB"}, Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "base", Endpoint: "http://model.local", ModelID: "old", APIKeyEnv: "MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "base"}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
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
