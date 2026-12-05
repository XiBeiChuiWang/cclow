package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestStreamableHTTPLostReplyDoesNotRepeatAfterRestart(t *testing.T) {
	remote := sdk.NewServer(&sdk.Implementation{Name: "lost-reply", Version: "1"}, nil)
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return remote }, nil)
	var effects atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rpc struct{ Method string }
		if r.Body != nil {
			data, err := io.ReadAll(r.Body)
			r.Body.Close()
			if err != nil {
				t.Error(err)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			_ = json.Unmarshal(data, &rpc)
		}
		if rpc.Method == "tools/call" {
			effects.Add(1)
			conn, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	assertLostResultDoesNotRepeat(t, domain.MCPConfig{Mode: "http", Endpoint: server.URL}, nil)
	if effects.Load() != 1 {
		t.Fatalf("side effect happened %d times", effects.Load())
	}
}

func TestStdioLostReplyDoesNotRepeatAfterRestart(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "effects")
	cfg := domain.MCPConfig{Mode: "stdio", Command: binary, Args: []string{"-test.run=^TestMCPStdioInterruptedFixture$"}}
	assertLostResultDoesNotRepeat(t, cfg, map[string]string{"MCP_TEST_EFFECTS": marker})
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "effect\n" {
		t.Fatalf("side effect record %q %v", data, err)
	}
}

func TestMCPStdioInterruptedFixture(t *testing.T) {
	marker := os.Getenv("MCP_TEST_EFFECTS")
	if marker == "" {
		return
	}
	remote := sdk.NewServer(&sdk.Implementation{Name: "lost-reply", Version: "1"}, nil)
	sdk.AddTool(remote, &sdk.Tool{Name: "write"}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
		file, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
		if err != nil {
			return nil, nil, err
		}
		if _, err = io.WriteString(file, "effect\n"); err != nil {
			file.Close()
			return nil, nil, err
		}
		if err = file.Close(); err != nil {
			return nil, nil, err
		}
		os.Exit(0)
		return nil, nil, nil
	})
	if err := remote.Run(context.Background(), &sdk.StdioTransport{}); err != nil {
		t.Fatal(err)
	}
}

func assertLostResultDoesNotRepeat(t *testing.T, cfg domain.MCPConfig, env map[string]string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	in := domain.Invocation{
		Run:      domain.Run{ID: "run", Tenant: "project", ConversationID: "topic"},
		Resource: domain.Resource{ID: "server", Data: data},
		Call:     domain.ToolCall{ID: "call", Definition: domain.ToolDefinition{Kind: "mcp", RemoteName: "write"}, Arguments: json.RawMessage(`{}`)},
		Env:      env,
	}
	executor := New(root)
	if result := executor.Execute(ctx, in); result.State != "unknown" {
		t.Fatalf("lost reply settled as %+v", result)
	}
	_ = executor.Close()
	restarted := New(root)
	defer restarted.Close()
	if result, found := restarted.Inspect(ctx, in); !found || result.State != "unknown" {
		t.Fatalf("lost reply was not preserved as uncertain evidence: %+v %v", result, found)
	}
	if result := restarted.Execute(ctx, in); result.State != "unknown" {
		t.Fatalf("replayed lost invocation settled as %+v", result)
	}
}
