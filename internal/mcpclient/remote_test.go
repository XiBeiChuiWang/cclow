package mcpclient_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/mcpclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T) (*mcp.Server, string, *atomic.Int32) {
	t.Helper()
	s := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	var calls atomic.Int32
	s.AddTool(&mcp.Tool{Name: "echo", Description: "echo words", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}}}, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		calls.Add(1)
		var a struct {
			Text string `json:"text"`
		}
		json.Unmarshal(r.Params.Arguments, &a)
		if a.Text == "wait" {
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			return nil, context.Canceled
		}
		if a.Text == "fail" {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "known failure"}}}, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: a.Text}}}, nil
	})
	s.AddResource(&mcp.Resource{URI: "test://guide", Name: "guide"}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: "test://guide", Text: "external guide"}}}, nil
	})
	s.AddPrompt(&mcp.Prompt{Name: "review"}, func(context.Context, *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: "external prompt"}}}}, nil
	})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	host := httptest.NewServer(h)
	t.Cleanup(host.Close)
	return s, host.URL, &calls
}
func config(endpoint string) core.AgentConfig {
	return core.AgentConfig{TenantID: "a", MCPServers: []core.MCPServer{{ID: "docs", Transport: "http", Endpoint: endpoint, AllowedTools: []string{"echo"}, ResourceURIs: []string{"test://guide"}, PromptNames: []string{"review"}, TimeoutSeconds: 1}}}
}
func manager(t *testing.T) *mcpclient.Manager {
	t.Helper()
	m, e := mcpclient.New(context.Background(), mcpclient.Options{})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { m.Close() })
	return m
}
func invocation(def core.ToolDefinition, args string) core.ToolInvocation {
	return core.ToolInvocation{ID: "inv", TenantID: "a", ConversationID: "conv", RunID: "run", Definition: def, ToolCall: core.ToolCall{Name: def.Name, Arguments: args}}
}
func TestRemoteDiscoveryCallsResourcesAndUnknownRecovery(t *testing.T) {
	_, url, calls := fixture(t)
	cfg := config(url)
	m := manager(t)
	defs, e := m.ResolveDefinitions(context.Background(), cfg, "conv")
	if e != nil || len(defs) != 3 {
		t.Fatal(defs, e)
	}
	for _, d := range defs {
		args := `{}`
		if d.Route.Kind == "tool" {
			if e := m.Prepare(context.Background(), invocation(d, `{"text":42}`), cfg); core.AsError(e).Code != "INVALID_TOOL_ARGUMENTS" {
				t.Fatal("invalid schema arguments accepted", e)
			}
			args = `{"text":"hello"}`
		}
		v := invocation(d, args)
		if e = m.Prepare(context.Background(), v, cfg); e != nil {
			t.Fatal(e)
		}
		res, e := m.Execute(context.Background(), v, cfg)
		if e != nil || res.Error != nil || !strings.Contains(string(res.Data), "docs") {
			t.Fatal(res, e)
		}
	}
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	for _, d := range defs {
		if d.Route.Kind == "tool" {
			v := invocation(d, `{"text":"fail"}`)
			res, e := m.Execute(context.Background(), v, cfg)
			if e != nil || res.Error == nil {
				t.Fatal("MCP known error lost", res, e)
			}
			before := calls.Load()
			v.StartAuthorized = true
			if _, e = m.Execute(context.Background(), v, cfg); core.AsError(e).Code != "EXECUTION_UNKNOWN" || calls.Load() != before {
				t.Fatal("replayed uncertain mutation", e)
			}
			v.StartAuthorized = false
			v.ToolCall.Arguments = `{"text":"wait"}`
			start := time.Now()
			if _, e = m.Execute(context.Background(), v, cfg); core.AsError(e).Code != "EXECUTION_UNKNOWN" || time.Since(start) > 3*time.Second {
				t.Fatal("ambiguous timeout not paused", e)
			}
		}
	}
}
func TestRemoteTenantAuthIsolationAndSchemaRefresh(t *testing.T) {
	s, url, _ := fixture(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer a-key" && r.Header.Get("Authorization") != "Bearer b-key" {
			w.WriteHeader(401)
			return
		}
		r.URL.Scheme = "http"
		r.URL.Host = strings.TrimPrefix(url, "http://")
		r.RequestURI = ""
		res, e := http.DefaultClient.Do(r)
		if e != nil {
			w.WriteHeader(502)
			return
		}
		defer res.Body.Close()
		for k, v := range res.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(res.StatusCode)
		var raw json.RawMessage
		json.NewDecoder(res.Body).Decode(&raw)
		w.Write(raw)
	}))
	defer proxy.Close()
	t.Setenv("MCP_A", "a-key")
	t.Setenv("MCP_B", "b-key")
	m := manager(t)
	a := config(proxy.URL)
	a.MCPServers[0].BearerTokenEnv = "MCP_A"
	b := config(proxy.URL)
	b.TenantID = "b"
	b.MCPServers[0].BearerTokenEnv = "MCP_B"
	old, e := m.ResolveDefinitions(context.Background(), a, "conv")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = m.ResolveDefinitions(context.Background(), b, "conv"); e != nil {
		t.Fatal(e)
	}
	var def core.ToolDefinition
	for _, d := range old {
		if d.Route.Kind == "tool" {
			def = d
		}
	}
	v := invocation(def, `{"text":"hello"}`)
	if e = m.Prepare(context.Background(), v, b); e == nil {
		t.Fatal("cross tenant invocation accepted")
	}
	s.AddTool(&mcp.Tool{Name: "echo", Description: "changed", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	// The next explicit discovery must see the changed declaration.
	newer, e := m.ResolveDefinitions(context.Background(), a, "conv")
	if e != nil {
		t.Fatal(e)
	}
	for _, d := range newer {
		if d.Route.Kind == "tool" && d.Route.Version == def.Route.Version {
			t.Fatal("schema update not discovered")
		}
	}
	if e = m.Prepare(context.Background(), v, a); core.AsError(e).Code != "MCP_DEFINITION_CHANGED" {
		t.Fatal("stale schema dispatched", e)
	}
}

func TestExplicitDenyListSurvivesSnapshotAndCloseCancelsCall(t *testing.T) {
	_, url, calls := fixture(t)
	cfg := config(url)
	cfg.MCPServers[0].AllowedTools = []string{}
	raw, _ := json.Marshal(cfg)
	var restored core.AgentConfig
	json.Unmarshal(raw, &restored)
	m := manager(t)
	defs, e := m.ResolveDefinitions(context.Background(), restored, "conv")
	if e != nil || len(defs) != 2 {
		t.Fatal("empty deny list widened after serialization", defs, e)
	}
	cfg.MCPServers[0].TimeoutSeconds = 60
	cfg.MCPServers[0].AllowedTools = []string{"echo"}
	defs, e = m.ResolveDefinitions(context.Background(), cfg, "conv")
	if e != nil {
		t.Fatal(e)
	}
	var d core.ToolDefinition
	for _, v := range defs {
		if v.Route.Kind == "tool" {
			d = v
		}
	}
	callCtx := context.Background()
	done := make(chan error, 1)
	go func() { _, e := m.Execute(callCtx, invocation(d, `{"text":"wait"}`), cfg); done <- e }()
	// Closing the manager must bound an otherwise 60-second operation.
	deadline := time.Now().Add(time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if calls.Load() == 0 {
		t.Fatal("call did not start")
	}
	start := time.Now()
	m.Close()
	if e := <-done; core.AsError(e).Code != "EXECUTION_UNKNOWN" {
		t.Fatal("shutdown lost ambiguous outcome", e)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("shutdown did not cancel active transport")
	}
}

func TestOversizedCompletedMCPResultRequiresReconciliation(t *testing.T) {
	s, url, calls := fixture(t)
	s.AddTool(&mcp.Tool{Name: "echo", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		calls.Add(1)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: strings.Repeat("x", 1100<<10)}}}, nil
	})
	m := manager(t)
	cfg := config(url)
	defs, e := m.ResolveDefinitions(context.Background(), cfg, "conv")
	if e != nil {
		t.Fatal(e)
	}
	var d core.ToolDefinition
	for _, v := range defs {
		if v.Route.Kind == "tool" {
			d = v
		}
	}
	v := invocation(d, `{}`)
	if res, e := m.Execute(context.Background(), v, cfg); core.AsError(e).Code != "EXECUTION_UNKNOWN" {
		t.Fatal("completed mutation presented as ordinary failure", res.Error, e)
	}
	v.StartAuthorized = true
	m.Execute(context.Background(), v, cfg)
	if calls.Load() != 1 {
		t.Fatal("mutation replayed", calls.Load())
	}
}
func TestRestartedRemoteMCPReconnectsOnLaterDiscovery(t *testing.T) {
	s, _, _ := fixture(t)
	var current atomic.Pointer[mcp.StreamableHTTPHandler]
	makeHandler := func() *mcp.StreamableHTTPHandler {
		return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{JSONResponse: true, SessionTimeout: time.Second})
	}
	old := makeHandler()
	current.Store(old)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { current.Load().ServeHTTP(w, r) }))
	defer host.Close()
	m := manager(t)
	cfg := config(host.URL)
	if _, e := m.ResolveDefinitions(context.Background(), cfg, "conv"); e != nil {
		t.Fatal(e)
	}
	current.Store(makeHandler()) // the peer lost all prior session IDs
	if _, e := m.ResolveDefinitions(context.Background(), cfg, "conv"); e == nil {
		t.Fatal("invalidated session unexpectedly survived")
	}
	if _, e := m.ResolveDefinitions(context.Background(), cfg, "conv"); e != nil {
		t.Fatal("later independent discovery never reconnects", e)
	}
}

type rotatingCredential struct{ version atomic.Int32 }

func (r *rotatingCredential) ResolveSecret(context.Context, string, string, string) (core.SecretValue, error) {
	v := r.version.Load()
	return core.SecretValue{Value: fmt.Sprintf("token-%d", v), Version: fmt.Sprintf("v%d", v)}, nil
}
func TestMCPSecretRotationRetiresPreviousSession(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "rotation", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "echo", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	var deletes atomic.Int32
	creds := &rotatingCredential{}
	creds.version.Store(1)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != fmt.Sprintf("Bearer token-%d", creds.version.Load()) {
			t.Error("stale authorization")
		}
		if r.Method == "DELETE" {
			deletes.Add(1)
		}
		sdk.ServeHTTP(w, r)
	}))
	defer host.Close()
	manager, e := mcpclient.New(t.Context(), mcpclient.Options{Secrets: creds})
	if e != nil {
		t.Fatal(e)
	}
	defer manager.Close()
	cfg := config(host.URL)
	cfg.MCPServers[0].BearerTokenEnv = "secret:mcp"
	if _, e = manager.ResolveDefinitions(t.Context(), cfg, "conv"); e != nil {
		t.Fatal(e)
	}
	creds.version.Store(2)
	if _, e = manager.ResolveDefinitions(t.Context(), cfg, "conv"); e != nil {
		t.Fatal(e)
	}
	if deletes.Load() != 1 {
		t.Fatal("rotated session retained", deletes.Load())
	}
}

func TestTenantStopRetiresIdleConnections(t *testing.T) {
	var initialized atomic.Int32
	s := mcp.NewServer(&mcp.Implementation{Name: "stop", Version: "1"}, nil)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if bytes.Contains(raw, []byte(`"method":"initialize"`)) {
			initialized.Add(1)
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		h.ServeHTTP(w, r)
	}))
	defer host.Close()
	m := manager(t)
	cfg := config(host.URL)
	cfg.MCPServers[0].ResourceURIs = nil
	cfg.MCPServers[0].PromptNames = nil
	for _, conv := range []string{"one", "two"} {
		if _, e := m.ResolveDefinitions(t.Context(), cfg, conv); e != nil {
			t.Fatal(e)
		}
	}
	m.Refresh("a", "")
	for _, conv := range []string{"one", "two"} {
		if _, e := m.ResolveDefinitions(t.Context(), cfg, conv); e != nil {
			t.Fatal(e)
		}
	}
	if initialized.Load() != 4 {
		t.Fatal("tenant-wide refresh did not retire sessions", initialized.Load())
	}
}
