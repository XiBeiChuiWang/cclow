package agent_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/mcpclient"
	"github.com/XiBeiChuiWang/cclow/internal/retrieval"
	"github.com/XiBeiChuiWang/cclow/internal/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAgentUsesScopedMCPAndRetrievalEvidence(t *testing.T) {
	s := store(t)
	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	mcpServer.AddTool(&mcp.Tool{Name: "lookup", Description: "Lookup external metadata", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "external metadata"}}}, nil
	})
	remote := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpServer }, &mcp.StreamableHTTPOptions{JSONResponse: true}))
	defer remote.Close()
	var searches atomic.Int32
	search := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		searches.Add(1)
		var req core.RetrievalRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.TenantScope != "a" || strings.Join(req.SourceIDs, ",") != "docs" {
			t.Error("untrusted scope", req)
		}
		json.NewEncoder(w).Encode(core.RetrievalResult{Hits: []core.RetrievalHit{{SourceID: "docs", DocumentID: "doc1", Snippet: "verified evidence", URL: "https://docs.example.com/one"}}})
	}))
	defer search.Close()
	manager, e := mcpclient.New(context.Background(), mcpclient.Options{})
	if e != nil {
		t.Fatal(e)
	}
	defer manager.Close()
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "binding", MaxSteps: 5, MaxAttempts: 2, MaxRunSeconds: 15, MCPServers: []core.MCPServer{{ID: "metadata", Transport: "http", Endpoint: remote.URL, TimeoutSeconds: 2}}, KnowledgeSources: []core.KnowledgeSource{{ID: "knowledge", Endpoint: search.URL, SourceIDs: []string{"docs"}, TopK: 4, TimeoutSeconds: 2}}}
	run := submitConfigured(t, s, cfg)
	var steps atomic.Int32
	model := providerFunc(func(ctx context.Context, request core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if steps.Add(1) == 1 {
			response := core.ModelResponse{FinishReason: "tool_calls"}
			for _, d := range request.Tools {
				switch d.Route.Adapter {
				case "mcp":
					response.ToolCalls = append(response.ToolCalls, core.ToolCall{ID: "metadata", Name: d.Name, Arguments: `{}`})
				case "retrieval":
					response.ToolCalls = append(response.ToolCalls, core.ToolCall{ID: "knowledge", Name: d.Name, Arguments: `{"query":"question"}`})
				}
			}
			if len(response.ToolCalls) != 2 {
				t.Error("extensions not discovered", request.Tools)
			}
			return response, nil
		}
		var text string
		for _, m := range request.Messages {
			if m.Role == "tool" {
				text += m.Content
			}
		}
		if !strings.Contains(text, "external metadata") || !strings.Contains(text, "verified evidence") {
			t.Error("tool results missing", text)
		}
		return core.ModelResponse{Text: "Answer with source https://docs.example.com/one", FinishReason: "stop"}, nil
	})
	startWithTools(t, s, model, tools.New(manager, retrieval.NewTools(retrieval.NewHTTP(nil))))
	done := wait(t, s, run, "succeeded")
	if done.ModelStepCount != 2 || searches.Load() != 1 {
		t.Fatal(done, searches.Load())
	}
}
