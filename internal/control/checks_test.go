package control_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestResponsesConnectivityCheckAllowsReasoningBudget(t *testing.T) {
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["max_output_tokens"] != float64(4096) {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"code":"insufficient_budget"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"OK\"}]}]}}\n\n")
	}))
	defer host.Close()
	t.Setenv("CHECK_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("MODEL", "probe-key")
	s, err := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{MasterKeyEnv: "CHECK_MASTER", Database: config.Database{DSNEnv: "DB"}, Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "model", Protocol: "openai_responses", Endpoint: host.URL, ModelID: "gpt-6.1-sol", APIKeyEnv: "MODEL", MaxOutputTokens: 16384}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "model"}}, Bindings: []config.Binding{{ID: "api", AgentID: "agent", Kind: "api"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	m, err := control.New(t.Context(), s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "manager"}
	if _, _, err = m.CreateCheck(t.Context(), p, "model-profiles", "model", core.CheckCommand{}, "check"); err != nil {
		t.Fatal(err)
	}
	j, err := s.ClaimCheck(t.Context(), "worker", time.Second)
	if err != nil || j == nil {
		t.Fatal(j, err)
	}
	runner, err := control.NewCheckRunner(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	result, err := runner.Run(t.Context(), *j)
	if err != nil || result["connected"] != true {
		t.Fatal(result, err)
	}
}

func TestReadOnlyModelCheckWorkerPersistsSafeResult(t *testing.T) {
	var requests atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		raw, _ := io.ReadAll(r.Body)
		if bytes.Contains(raw, []byte("business-secret")) {
			t.Error("business data entered probe")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"OK\",\"reasoning_content\":\"private-provider-reasoning\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer host.Close()
	t.Setenv("CHECK_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("MODEL", "probe-key")
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.Migrate(t.Context())
	cfg := &config.Config{MasterKeyEnv: "CHECK_MASTER", Database: config.Database{DSNEnv: "DB"}, Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "model", Endpoint: host.URL, ModelID: "model", APIKeyEnv: "MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "model"}}, Bindings: []config.Binding{{ID: "api", AgentID: "agent", Kind: "api"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	manager, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "manager"}
	op, _, e := manager.CreateCheck(t.Context(), p, "model-profiles", "model", core.CheckCommand{}, "check")
	if e != nil {
		t.Fatal(e)
	}
	runner, e := control.NewCheckRunner(t.Context(), manager)
	if e != nil {
		t.Fatal(e)
	}
	defer runner.Close()
	worker := control.NewCheckWorker(s, runner, control.CheckWorkerOptions{PollInterval: 5 * time.Millisecond, LeaseDuration: time.Second})
	worker.Start(t.Context())
	defer worker.Close(context.Background())
	deadline := time.Now().Add(3 * time.Second)
	for {
		saved, e := s.GetOperation(t.Context(), "a", op.ID)
		if e != nil {
			t.Fatal(e)
		}
		if saved.Status == "succeeded" {
			raw, _ := json.Marshal(saved)
			if bytes.Contains(raw, []byte("probe-key")) || bytes.Contains(raw, []byte("private-provider-reasoning")) {
				t.Fatal(string(raw))
			}
			break
		}
		if saved.Status == "failed" || time.Now().After(deadline) {
			t.Fatal(saved)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if requests.Load() != 1 {
		t.Fatal(requests.Load())
	}
}

func TestDisableTenantRegistersDurableCancellation(t *testing.T) {
	t.Setenv("CHECK_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	cfg := &config.Config{MasterKeyEnv: "CHECK_MASTER", Database: config.Database{DSNEnv: "DB"}, Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "model", Endpoint: "https://example.com", ModelID: "model", APIKeyEnv: "MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "model"}}, Bindings: []config.Binding{{ID: "api", AgentID: "agent", Kind: "api"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	m, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "app"}
	c, _, e := s.CreateConversation(t.Context(), p, core.CreateConversation{BindingID: "api", AgentID: "agent"}, "conv")
	if e != nil {
		t.Fatal(e)
	}
	r, _, e := s.SubmitRun(t.Context(), p, c.ID, core.CreateRun{SourceRequestID: "one", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "hi"}}}}, "one", core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "api"})
	if e != nil {
		t.Fatal(e)
	}
	old, e := m.Get(t.Context(), "a", "tenant", "a")
	if e != nil {
		t.Fatal(e)
	}
	var body map[string]any
	json.Unmarshal(old.Body, &body)
	body["enabled"] = false
	raw, _ := json.Marshal(body)
	if _, _, e = m.Mutate(t.Context(), p, "tenant", "a", raw, old.Version, false, "disable", nil); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetRun(t.Context(), "a", r.ID)
	if e != nil || !saved.CancelRequested || saved.Status != "canceled" {
		t.Fatal(saved, e)
	}
}
