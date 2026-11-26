package httpapi_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/agent"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/auth"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/httpapi"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"github.com/cloudwego/hertz/pkg/app/server"
)

type provider func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error)

func (p provider) Generate(c context.Context, q core.ModelRequest, f func(core.Delta)) (core.ModelResponse, error) {
	return p(c, q, f)
}

type fixture struct {
	cfg          *config.Config
	url          string
	client       *http.Client
	store        *storemysql.Store
	runtime      *agent.Runtime
	files        *artifact.Local
	artifactRoot string
}

func setup(t *testing.T, p core.ModelProvider, factories ...func(*artifact.Local) core.ToolExecutor) *fixture {
	return setupConfigured(t, p, nil, factories...)
}
func setupConfigured(t *testing.T, p core.ModelProvider, mutate func(*config.Config), factories ...func(*artifact.Local) core.ToolExecutor) *fixture {
	t.Helper()
	ctx := context.Background()
	s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	t.Setenv("TEST_MODEL", "fixture-model-key")
	t.Setenv("TEST_API_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("TEST_API_A", "key-a")
	t.Setenv("TEST_API_B", "key-b")
	t.Setenv("TEST_API_NARROW", "narrow")
	t.Setenv("TEST_API_DENIED", "denied")
	t.Setenv("TEST_API_ADMIN", "admin-key")
	t.Setenv("TEST_API_ISOLATED", "isolated")
	cfg := &config.Config{MasterKeyEnv: "TEST_API_MASTER", PlatformKeyEnv: "TEST_API_ADMIN", Listen: "127.0.0.1:0", MaxActive: 20, PollMillis: 10}
	for _, id := range []string{"a", "b"} {
		cfg.Tenants = append(cfg.Tenants, config.Tenant{ID: id, Models: []core.ModelConfig{{ID: "m", Protocol: "openai_chat", ModelID: "test", Endpoint: "http://localhost", APIKeyEnv: "TEST_MODEL", TimeoutSeconds: 5}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "m", MaxSteps: 10, MaxAttempts: 2, MaxRunSeconds: 30}, {ID: "other", ModelProfileID: "m", MaxSteps: 10, MaxAttempts: 2, MaxRunSeconds: 30}}, Bindings: []config.Binding{{ID: "binding", Kind: "api", AgentID: "agent", AllowedAgentIDs: []string{"other"}}, {ID: "private", Kind: "api", AgentID: "other"}}})
	}
	cfg.AccessKeys = []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "TEST_API_A"}, {TenantID: "b", SubjectID: "app", KeyEnv: "TEST_API_B"}, {TenantID: "a", SubjectID: "app", KeyEnv: "TEST_API_NARROW", AllowedAgentIDs: []string{"agent"}}, {TenantID: "a", SubjectID: "denied", KeyEnv: "TEST_API_DENIED", AllowedAgentIDs: []string{}}}
	cfg.AccessKeys = append(cfg.AccessKeys, config.AccessKey{TenantID: "a", SubjectID: "other-app", KeyEnv: "TEST_API_ISOLATED", AllowedAgentIDs: []string{"agent"}})
	if mutate != nil {
		mutate(cfg)
	}
	resolver, e := auth.New(cfg.AccessKeys)
	if e != nil {
		t.Fatal(e)
	}
	artifactRoot := t.TempDir()
	files, e := artifact.NewLocal(artifactRoot)
	if e != nil {
		t.Fatal(e)
	}
	var tools core.ToolExecutor
	if len(factories) > 0 {
		tools = factories[0](files)
	}
	r := agent.New(s, p, agent.Options{Tools: tools, PollInterval: 10 * time.Millisecond, LeaseDuration: time.Second})
	r.Start(ctx)
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	h := httpapi.NewWithArtifacts(s, r, resolver, cfg, files, server.WithListener(ln))
	done := make(chan error, 1)
	go func() { done <- h.Run() }()
	t.Cleanup(func() {
		h.Engine.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("HTTP server did not stop")
		}
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if e := r.Close(c); e != nil {
			t.Error(e)
		}
	})
	f := &fixture{cfg: cfg, url: "http://" + ln.Addr().String(), client: &http.Client{Timeout: 5 * time.Second}, store: s, runtime: r, files: files, artifactRoot: artifactRoot}
	for until := time.Now().Add(3 * time.Second); ; {
		res, e := f.client.Get(f.url + "/healthz")
		if e == nil {
			res.Body.Close()
			break
		}
		if time.Now().After(until) {
			t.Fatal(e)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return f
}
func answer(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
	return core.ModelResponse{Text: "answer", FinishReason: "stop"}, nil
}
func (f *fixture) request(t *testing.T, method, path, key, id string, body any) (*http.Response, []byte) {
	t.Helper()
	var raw []byte
	switch v := body.(type) {
	case string:
		raw = []byte(v)
	case nil:
	default:
		raw, _ = json.Marshal(v)
	}
	req, e := http.NewRequest(method, f.url+path, bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if id != "" {
		req.Header.Set("Idempotency-Key", id)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, e := io.ReadAll(res.Body)
	if e != nil {
		t.Fatal(e)
	}
	return res, b
}
func decode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if e := json.Unmarshal(b, &v); e != nil {
		t.Fatalf("decode %s: %v", b, e)
	}
	return v
}
func expect(t *testing.T, res *http.Response, b []byte, status int) {
	t.Helper()
	if res.StatusCode != status {
		t.Fatalf("expected %d, got %d: %s", status, res.StatusCode, b)
	}
}
func (f *fixture) conversation(t *testing.T, key, binding, agentID string) core.Conversation {
	res, b := f.request(t, "POST", "/v1/conversations", key, core.NewID("req"), core.CreateConversation{BindingID: binding, AgentID: agentID})
	expect(t, res, b, 201)
	return decode[core.Conversation](t, b)
}
func (f *fixture) submit(t *testing.T, c core.Conversation, key, id string) core.Run {
	res, b := f.request(t, "POST", "/v1/conversations/"+c.ID+"/runs", key, id, core.CreateRun{SourceRequestID: id, Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "hello"}}}})
	expect(t, res, b, 202)
	r := decode[core.Run](t, b)
	if res.Header.Get("Location") != "/v1/runs/"+r.ID {
		t.Fatalf("missing location %v", res.Header)
	}
	return r
}
func (f *fixture) terminal(t *testing.T, id string) core.Run {
	t.Helper()
	for until := time.Now().Add(4 * time.Second); ; {
		r, e := f.store.GetRun(context.Background(), "a", id)
		if e != nil {
			t.Fatal(e)
		}
		if r.Terminal() {
			return r
		}
		if time.Now().After(until) {
			t.Fatal("run not terminal", r)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHTTPBoundariesAndDurableCommands(t *testing.T) {
	f := setup(t, provider(answer))
	for _, key := range []string{"", "bad"} {
		res, b := f.request(t, "GET", "/v1/info", key, "", nil)
		expect(t, res, b, 401)
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/problem+json") || res.Header.Get("X-Request-ID") == "" {
			t.Fatal("problem details headers missing")
		}
	}
	for _, body := range []string{`{"binding_id":"binding","tenant_id":"b"}`, `{"binding_id":"binding"} {}`, `null`} {
		res, b := f.request(t, "POST", "/v1/conversations", "key-a", "invalid", body)
		expect(t, res, b, 400)
	}
	res, b := f.request(t, "POST", "/v1/conversations", "key-a", "", `{"binding_id":"binding"}`)
	expect(t, res, b, 400)
	a := f.conversation(t, "key-a", "binding", "")
	other := f.conversation(t, "key-a", "binding", "other")
	private := f.conversation(t, "key-a", "private", "")
	for _, key := range []string{"key-b", "denied"} {
		res, b = f.request(t, "GET", "/v1/conversations/"+a.ID, key, "", nil)
		expect(t, res, b, 404)
	}
	for _, id := range []string{other.ID, private.ID} {
		res, b = f.request(t, "GET", "/v1/conversations/"+id, "narrow", "", nil)
		expect(t, res, b, 404)
	}
	res, b = f.request(t, "GET", "/v1/conversations?limit=1", "narrow", "", nil)
	expect(t, res, b, 200)
	page := decode[core.Page[core.Conversation]](t, b)
	if len(page.Items) != 1 || page.Items[0].ID != a.ID || page.HasMore {
		t.Fatalf("scope pagination leaked: %s", b)
	}
	res, b = f.request(t, "GET", "/v1/conversations", "denied", "", nil)
	expect(t, res, b, 200)
	if len(decode[core.Page[core.Conversation]](t, b).Items) != 0 {
		t.Fatal("deny-all constraint lost")
	}
	r := f.submit(t, a, "key-a", "run-key")
	same := f.submit(t, a, "key-a", "run-key")
	if r.ID != same.ID {
		t.Fatal("duplicate run")
	}
	res, b = f.request(t, "POST", "/v1/conversations/"+a.ID+"/runs", "key-a", "run-key", `{"source_request_id":"run-key","input":{"content":[{"type":"text","text":"changed"}]}}`)
	expect(t, res, b, 409)
	for _, path := range []string{"/v1/runs/" + r.ID, "/v1/conversations/" + a.ID + "/messages", "/v1/conversations/" + a.ID + "/snapshot", "/v1/conversations/" + a.ID + "/events"} {
		res, b = f.request(t, "GET", path, "key-b", "", nil)
		expect(t, res, b, 404)
	}
	res, b = f.request(t, "GET", "/v1/conversations/"+a.ID+"/events?after_event_id="+other.ID+":0", "key-a", "", nil)
	expect(t, res, b, 400)
	if done := f.terminal(t, r.ID); done.Status != "succeeded" {
		t.Fatal(done)
	}
	res, b = f.request(t, "POST", "/v1/runs/"+r.ID+"/cancellations", "key-a", "cancel", `{}`)
	expect(t, res, b, 202)
	if decode[core.Run](t, b).Status != "succeeded" {
		t.Fatal("cancel overwrote completed run")
	}
	res, b = f.request(t, "GET", "/v1/conversations/"+a.ID+"/messages?limit=1", "key-a", "", nil)
	expect(t, res, b, 200)
	mp := decode[core.Page[core.Message]](t, b)
	if len(mp.Items) != 1 || !mp.HasMore || mp.NextCursor == "" {
		t.Fatalf("message cursor: %s", b)
	}
	res, b = f.request(t, "GET", "/v1/conversations/"+a.ID+"/messages?cursor="+mp.NextCursor, "key-a", "", nil)
	expect(t, res, b, 200)
	if decode[core.Page[core.Message]](t, b).Items[0].Role != "assistant" {
		t.Fatal("message continuation")
	}
	res, b = f.request(t, "GET", "/v1/conversations/"+other.ID+"/messages?cursor="+mp.NextCursor, "key-a", "", nil)
	expect(t, res, b, 400)
	res, b = f.request(t, "GET", "/v1/runs", "narrow", "", nil)
	expect(t, res, b, 200)
	if len(decode[core.Page[core.Run]](t, b).Items) != 1 {
		t.Fatalf("run list %s", b)
	}
}

func TestSSEDisconnectAndReplay(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	f := setup(t, provider(func(ctx context.Context, q core.ModelRequest, emit func(core.Delta)) (core.ModelResponse, error) {
		close(entered)
		select {
		case <-release:
			emit(core.Delta{Type: "message.delta", Text: "answer"})
			return answer(ctx, q, emit)
		case <-ctx.Done():
			return core.ModelResponse{}, ctx.Err()
		}
	}))
	c := f.conversation(t, "key-a", "binding", "")
	r := f.submit(t, c, "key-a", "run")
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("provider not entered")
	}
	open := func(cursor string) *http.Response {
		req, _ := http.NewRequest("GET", f.url+"/v1/conversations/"+c.ID+"/events/stream", nil)
		req.Header.Set("Authorization", "Bearer key-a")
		if cursor != "" {
			req.Header.Set("Last-Event-ID", cursor)
		}
		res, e := f.client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != 200 {
			t.Fatal(res.Status)
		}
		return res
	}
	stream := open("")
	reader := bufio.NewReader(stream.Body)
	cursor := ""
	for cursor == "" {
		line, e := reader.ReadString('\n')
		if e != nil {
			t.Fatal(e)
		}
		if strings.HasPrefix(line, "id:") {
			cursor = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
		}
	}
	stream.Body.Close()
	close(release)
	if done := f.terminal(t, r.ID); done.Status != "succeeded" {
		t.Fatal("disconnect canceled run", done)
	}
	replay := open(cursor)
	defer replay.Body.Close()
	reader = bufio.NewReader(replay.Body)
	lastID := ""
	for {
		line, e := reader.ReadString('\n')
		if e != nil {
			t.Fatal(e)
		}
		if strings.HasPrefix(line, "id:") {
			lastID = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
		}
		if strings.TrimSpace(line) == "event: run.completed" {
			if lastID == "" || lastID == cursor {
				t.Fatal("replay missing newer durable ID")
			}
			break
		}
	}
	res, b := f.request(t, "GET", fmt.Sprintf("/v1/conversations/%s/snapshot", c.ID), "key-a", "", nil)
	expect(t, res, b, 200)
	snapshot := decode[core.Snapshot](t, b)
	if len(snapshot.Messages) != 2 || snapshot.Messages[1].Content[0].Text != "answer" {
		t.Fatalf("bad snapshot %s", b)
	}
}

func (f *fixture) adminTerminal(t *testing.T, id string) core.Run {
	t.Helper()
	for until := time.Now().Add(5 * time.Second); ; {
		res, b := f.request(t, "GET", "/admin/v1/tenants/a/runs/"+id, "admin-key", "", nil)
		expect(t, res, b, 200)
		v := decode[core.Run](t, b)
		if v.Terminal() || v.Status == "needs_attention" {
			return v
		}
		if time.Now().After(until) {
			t.Fatalf("admin task did not finish: %+v", v)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
