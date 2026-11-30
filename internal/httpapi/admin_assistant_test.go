package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestAdminAssistantUsesSelectedPublicModelAndUpdatesTheProjectThroughControl(t *testing.T) {
	f := controlFixture(t)
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model    string                           `json:"model"`
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
			t.Error(e)
		}
		if r.Header.Get("Authorization") != "Bearer test-private-model-key" {
			t.Error("public model credential not resolved")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		n := calls.Add(1)
		if n == 1 {
			if in.Model != "public-primary" {
				t.Errorf("expected selected public model, got %s", in.Model)
			}
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"我来更新 Agent。\",\"tool_calls\":[{\"index\":0,\"id\":\"tool-1\",\"type\":\"function\",\"function\":{\"name\":\"configure_agent\",\"arguments\":\"{\\\"project_id\\\":\\\"a\\\",\\\"agent_id\\\":\\\"agent\\\",\\\"system_prompt\\\":\\\"Updated from assistant\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n")
			return
		}
		if n == 2 && (in.Model != "public-primary" || in.Messages[len(in.Messages)-1].Role != "tool" || !strings.Contains(in.Messages[len(in.Messages)-1].Content, `"ok":true`)) {
			t.Errorf("expected successful tool output and pinned public model: %+v", in)
		}
		if n == 3 && in.Model != "public-alternate" {
			t.Errorf("next turn did not switch model: %s", in.Model)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"操作完成\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	path := "/admin/v1/assistant/turns"
	input := `{"model_id":"m","messages":[{"role":"user","content":"更新项目 a 的 Agent"}]}`
	res, raw := f.request(t, "POST", path, "key-a", "blocked", input)
	expect(t, res, raw, 403)
	res, raw = f.request(t, "POST", path, "admin-key", "local-only", input)
	expect(t, res, raw, 404)
	res, raw = f.request(t, "POST", "/admin/v1/secrets", "admin-key", "assistant-secret", `{"id":"assistant-key","purpose":"model","value":"test-private-model-key"}`)
	expect(t, res, raw, 201)
	for id, name := range map[string]string{"m": "public-primary", "alternate": "public-alternate"} {
		res, raw = f.request(t, "POST", "/admin/v1/model-profiles", "admin-key", "model-"+id, fmt.Sprintf(`{"id":%q,"protocol":"openai_chat","model_id":%q,"endpoint":%q,"credential_ref":{"scope":"platform","id":"assistant-key"}}`, id, name, model.URL))
		expect(t, res, raw, 201)
	}
	res, raw = f.request(t, "POST", path, "admin-key", "first", input)
	expect(t, res, raw, 200)
	stream := string(raw)
	first := strings.Index(stream, "我来更新 Agent。")
	activity := strings.Index(stream, "event: assistant.activity")
	final := strings.Index(stream, "操作完成")
	if first < 0 || activity <= first || final <= activity || !strings.Contains(stream, "event: assistant.done") || strings.Contains(stream, "test-private-model-key") {
		t.Fatalf("unexpected assistant stream: %s", stream)
	}
	res, raw = f.request(t, "POST", path, "admin-key", "first", input)
	expect(t, res, raw, 409)
	if !strings.Contains(string(raw), "ASSISTANT_TURN_ALREADY_SUBMITTED") {
		t.Fatalf("unexpected turn replay: %s", raw)
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/agents/agent", "admin-key", "", nil)
	expect(t, res, raw, 200)
	if !strings.Contains(string(raw), "Updated from assistant") {
		t.Fatalf("Agent changed only in transcript: %s", raw)
	}
	res, raw = f.request(t, "POST", path, "admin-key", "second", `{"model_id":"alternate","messages":[{"role":"user","content":"现在如何？"}]}`)
	expect(t, res, raw, 200)
	if calls.Load() != 3 || !strings.Contains(string(raw), "操作完成") {
		t.Fatalf("alternate model not called: %d %s", calls.Load(), raw)
	}
}

func TestAdminAssistantStopsModelOnStreamDisconnect(t *testing.T) {
	f := controlFixture(t)
	called, canceled := make(chan struct{}), make(chan struct{})
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(called)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-time.After(7 * time.Second):
		}
	}))
	defer model.Close()
	res, raw := f.request(t, "POST", "/admin/v1/secrets", "admin-key", "cancel-key", `{"id":"cancel-key","purpose":"model","value":"cancel-test-secret"}`)
	expect(t, res, raw, 201)
	res, raw = f.request(t, "POST", "/admin/v1/model-profiles", "admin-key", "cancel-model", fmt.Sprintf(`{"id":"cancel-model","protocol":"openai_chat","model_id":"public","endpoint":%q,"credential_ref":{"scope":"platform","id":"cancel-key"},"timeout_seconds":6}`, model.URL))
	expect(t, res, raw, 201)
	req, err := http.NewRequest("POST", f.url+"/admin/v1/assistant/turns", strings.NewReader(`{"model_id":"cancel-model","messages":[{"role":"user","content":"检查"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "cancel-turn")
	resp, err := f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("stream returned %d", resp.StatusCode)
	}
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("model not called")
	}
	_ = resp.Body.Close()
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("closing the stream did not cancel the pending model call")
	}
}

func TestAdminAssistantReusesSharedCLIAndDeliversAuthorizationLinkOnlyToBrowser(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "tools", "packages", "lark-cli-1.0.100", "bin", "lark-cli")
	if err := os.MkdirAll(filepath.Dir(entry), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry, []byte("#!/bin/sh\nprintf 'lark-cli version 1.0.100\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "tools", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../packages/lark-cli-1.0.100/bin/lark-cli", filepath.Join(bin, "lark-cli")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FIXTURE_FEISHU_SECRET", "fixture-feishu-secret")
	t.Setenv("FIXTURE_FEISHU_VERIFY", "fixture-verification-token")
	f := setupConfigured(t, provider(answer), func(cfg *config.Config) {
		cfg.Environment.DataRoot = root
		cfg.Environment.EnabledDrivers = []string{"local"}
		cfg.PublicURL = "https://console.example"
		cfg.Tenants[0].Execution = &core.ExecutionConfig{Driver: "local"}
		cfg.Tenants[0].Bindings = append(cfg.Tenants[0].Bindings, config.Binding{ID: "feishu", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{AppID: "fixture-app", AppSecretEnv: "FIXTURE_FEISHU_SECRET", VerificationTokenEnv: "FIXTURE_FEISHU_VERIFY", GroupPolicy: "all"}})
	})
	m, err := control.New(t.Context(), f.store, f.cfg)
	if err != nil {
		t.Fatal(err)
	}
	w := control.NewManagementWorker(m)
	w.Start(t.Context())
	t.Cleanup(func() { _ = w.Close(context.Background()) })
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if calls.Add(1) == 1 {
			arguments := []struct {
				name  string
				value map[string]string
			}{
				{"install_public_cli", map[string]string{"id": "lark-cli"}},
				{"bind_public_cli", map[string]string{"project_id": "a", "tool_id": "lark-cli-1.0.100"}},
				{"prepare_feishu_cli", map[string]string{"project_id": "a", "binding_id": "lark-cli", "channel_id": "feishu", "mode": "project"}},
			}
			tools := []map[string]any{}
			for i, arg := range arguments {
				value, _ := json.Marshal(arg.value)
				tools = append(tools, map[string]any{"index": i, "id": fmt.Sprintf("call-%d", i), "type": "function", "function": map[string]any{"name": arg.name, "arguments": string(value)}})
			}
			chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": tools}, "finish_reason": "tool_calls"}}})
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
			return
		}
		for _, m := range input.Messages[len(input.Messages)-3:] {
			if !strings.Contains(string(m.Content), `\"ok\":true`) || strings.Contains(string(m.Content), "/connect/") || strings.Contains(string(m.Content), "fixture-feishu-secret") {
				t.Errorf("unexpected model-visible tool result: %s", m.Content)
			}
		}
		if !strings.Contains(string(input.Messages[len(input.Messages)-3].Content), `\"tool_id\":\"lark-cli-1.0.100\"`) {
			t.Error("installation did not return the exact installed version's tool ID")
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"请打开授权链接\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	res, raw := f.request(t, "POST", "/admin/v1/secrets", "admin-key", "shared-key", `{"id":"shared-key","purpose":"model","value":"fixture-model"}`)
	expect(t, res, raw, 201)
	res, raw = f.request(t, "POST", "/admin/v1/model-profiles", "admin-key", "shared-model", fmt.Sprintf(`{"id":"shared-model","protocol":"openai_chat","model_id":"public","endpoint":%q,"credential_ref":{"scope":"platform","id":"shared-key"}}`, model.URL))
	expect(t, res, raw, 201)
	res, raw = f.request(t, "POST", "/admin/v1/assistant/turns", "admin-key", "install-bind-connect", `{"model_id":"shared-model","messages":[{"role":"user","content":"复用公用飞书 CLI 并绑定项目账号"}]}`)
	expect(t, res, raw, 200)
	if !strings.Contains(string(raw), "https://console.example/connect/v1/sessions/") || !strings.Contains(string(raw), `"job_id":"management_`) {
		t.Fatalf("missing protected UI link or job progress: %s", raw)
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/cli-bindings/lark-cli", "admin-key", "", nil)
	expect(t, res, raw, 200)
	if !strings.Contains(string(raw), `"mode":"project"`) || !strings.Contains(string(raw), "1.0.100") {
		t.Fatalf("binding not saved: %s", raw)
	}
}

func TestAdminAssistantSelectsPublicSkillGroupAndRejectsUnknownTools(t *testing.T) {
	f, report, search := skillGroupFixture(t)
	res, raw := f.request(t, "POST", "/admin/v1/skill-groups", "admin-key", "assistant-fixture-group", map[string]any{"id": "office", "name": "办公", "skills": []any{report, search}})
	expect(t, res, raw, 201)
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch calls.Add(1) {
		case 1:
			fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"x","type":"function","function":{"name":"use_public_skills","arguments":"{\"project_id\":\"b\",\"group_id\":\"office\"}"}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
			return
		case 3:
			fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"y","type":"function","function":{"name":"shell","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
			return
		}
		messages := request.Messages
		if len(messages) < 2 || !strings.Contains(string(messages[len(messages)-1].Content), `\"skill_ids\":[\"report\",\"search\"]`) {
			t.Errorf("unexpected management tool results: %+v", messages)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"已选用公共技能\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	res, raw = f.request(t, "POST", "/admin/v1/secrets", "admin-key", "assistant-key", `{"id":"assistant-key","purpose":"model","value":"local-test-secret"}`)
	expect(t, res, raw, 201)
	res, raw = f.request(t, "POST", "/admin/v1/model-profiles", "admin-key", "assistant-model", fmt.Sprintf(`{"id":"office-model","protocol":"openai_chat","model_id":"office","endpoint":%q,"credential_ref":{"scope":"platform","id":"assistant-key"}}`, model.URL))
	expect(t, res, raw, 201)
	res, raw = f.request(t, "POST", "/admin/v1/assistant/turns", "admin-key", "use-skills", `{"model_id":"office-model","messages":[{"role":"user","content":"项目 b 使用办公 Skill 组"}]}`)
	expect(t, res, raw, 200)
	if !strings.Contains(string(raw), "event: assistant.done") {
		t.Fatalf("assistant did not complete skill selection: %s", raw)
	}
	for _, ref := range []struct{ ID, RevisionID string }{{report.ID, report.RevisionID}, {search.ID, search.RevisionID}} {
		res, raw = f.request(t, "GET", "/admin/v1/tenants/b/skills/"+ref.ID, "admin-key", "", nil)
		expect(t, res, raw, 200)
		if !strings.Contains(string(raw), ref.RevisionID) {
			t.Fatalf("public Skill revision was not pinned: %s", raw)
		}
	}
	res, raw = f.request(t, "POST", "/admin/v1/assistant/turns", "admin-key", "reject-shell", `{"model_id":"office-model","messages":[{"role":"user","content":"检查扩展能力"}]}`)
	expect(t, res, raw, 200)
	if !strings.Contains(string(raw), "MODEL_UNEXPECTED_TOOL_CALL") || strings.Contains(string(raw), "assistant.activity") {
		t.Fatalf("unexpected shell handling: %s", raw)
	}
}
