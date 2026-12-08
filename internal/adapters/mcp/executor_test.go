package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestStreamableHTTPDiscoveryAndJournal(t *testing.T) {
	ctx := context.Background()
	server := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	var calls atomic.Int32
	type parameters struct {
		Value string `json:"value"`
	}
	sdk.AddTool(server, &sdk.Tool{Name: "echo", Description: "Echo an input"}, func(ctx context.Context, req *sdk.CallToolRequest, p parameters) (*sdk.CallToolResult, any, error) {
		calls.Add(1)
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: p.Value}}}, nil, nil
	})
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-key" || r.Header.Get("X-Test") != "configured" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer h.Close()
	root := t.TempDir()
	ex := New(root)
	cfg := domain.MCPConfig{Mode: "http", Endpoint: h.URL, Headers: map[string]string{"X-Test": "configured"}}
	defs, err := ex.Discover(ctx, "tenant", cfg, "fixture-key", nil)
	if err != nil || len(defs) != 1 || defs[0].RemoteName != "echo" || defs[0].Kind != "mcp" || len(defs[0].Schema) == 0 {
		t.Fatalf("discovery %+v %v", defs, err)
	}
	data, _ := json.Marshal(cfg)
	in := domain.Invocation{Run: domain.Run{ID: "run", Tenant: "tenant", ConversationID: "conversation"}, Resource: domain.Resource{ID: "target", Data: data}, Credential: "fixture-key", Call: domain.ToolCall{ID: "call", Definition: defs[0], Arguments: json.RawMessage(`{"value":"actual result"}`)}}
	got := ex.Execute(ctx, in)
	if got.State != "succeeded" || got.Text != "actual result" {
		t.Fatalf("result %+v", got)
	}
	restarted := New(root)
	got, ok := restarted.Inspect(ctx, in)
	if !ok || got.Text != "actual result" {
		t.Fatalf("inspect %+v %v", got, ok)
	}
	restarted.Execute(ctx, in)
	if calls.Load() != 1 {
		t.Fatalf("called %d times", calls.Load())
	}
	cfg.Mode = "streamable_http"
	if _, err := ex.Discover(ctx, "tenant", cfg, "fixture-key", nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("old transport alias returned %v, want invalid transport", err)
	}
}

func TestMCPAdvertisedToolUsesRemoteName(t *testing.T) {
	defs := []domain.ToolDefinition{{Name: "display-name", RemoteName: "remote-name"}, {Name: "only-display-name"}}
	if !advertised(defs, "remote-name") || advertised(defs, "only-display-name") {
		t.Fatal("only advertised remote names should authorize MCP tool calls")
	}
}

func TestStdioKeepsOneSessionPerConversation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ex := New(t.TempDir())
	defer ex.Close()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfg := domain.MCPConfig{Mode: "stdio", Command: binary, Args: []string{"-test.run=^TestMCPStdioFixture$"}}
	env := map[string]string{"MCP_TEST_FIXTURE": "enabled", "MCP_TEST_KEY": "fixture-token"}
	tools, err := ex.Discover(ctx, "tenant", cfg, "", env)
	if err != nil || len(tools) != 1 || tools[0].RemoteName != "count" {
		t.Fatalf("stdio discovery %+v %v", tools, err)
	}
	data, _ := json.Marshal(cfg)
	in := domain.Invocation{Run: domain.Run{ID: "run", Tenant: "tenant", ConversationID: "one"}, Resource: domain.Resource{ID: "target", Data: data}, Env: env, Call: domain.ToolCall{ID: "first", Definition: tools[0], Arguments: json.RawMessage(`{}`)}}
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "count 1" {
		t.Fatalf("first call %+v", got)
	}
	in.Call.ID = "second"
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "count 2" {
		t.Fatalf("second call %+v", got)
	}
	in.Run.ConversationID = "two"
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "count 1" {
		t.Fatalf("other conversation %+v", got)
	}
}

func TestMCPStdioFixture(t *testing.T) {
	if os.Getenv("MCP_TEST_FIXTURE") != "enabled" {
		return
	}
	server := sdk.NewServer(&sdk.Implementation{Name: "stdio-fixture", Version: "1"}, nil)
	count := 0
	sdk.AddTool(server, &sdk.Tool{Name: "count"}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
		if os.Getenv("MCP_TEST_KEY") != "fixture-token" {
			return nil, nil, errors.New("missing configured credential environment")
		}
		count++
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: fmt.Sprintf("count %d", count)}}}, nil, nil
	})
	if err := server.Run(context.Background(), &sdk.StdioTransport{}); err != nil {
		t.Fatal(err)
	}
}
