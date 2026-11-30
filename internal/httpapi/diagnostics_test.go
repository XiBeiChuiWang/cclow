package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"strings"
	"testing"
)

type diagnosticsTool struct{}

func (diagnosticsTool) Definitions(core.AgentConfig) []core.ToolDefinition {
	return []core.ToolDefinition{{Name: "diagnostic", Parameters: json.RawMessage(`{"type":"object"}`)}}
}
func (diagnosticsTool) Prepare(context.Context, core.ToolInvocation, core.AgentConfig) error {
	return nil
}
func (diagnosticsTool) Execute(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Stdout: "private-output", ExitCode: 0}, nil
}
func (diagnosticsTool) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Canceled: true}, nil
}
func TestConversationPatchCASAndSafeExecutionViews(t *testing.T) {
	model := provider(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Messages[len(q.Messages)-1].Role == "tool" {
			return core.ModelResponse{Text: "done", Reasoning: "private-reasoning", FinishReason: "stop"}, nil
		}
		return core.ModelResponse{Reasoning: "private-reasoning", FinishReason: "tool_calls", ToolCalls: []core.ToolCall{{ID: "call", Name: "diagnostic", Arguments: `{"token":"private-argument"}`}}}, nil
	})
	f := setup(t, model, func(*artifact.Local) core.ToolExecutor { return diagnosticsTool{} })
	res, b := f.request(t, "POST", "/v1/conversations", "key-a", "conv", `{"binding_id":"binding"}`)
	expect(t, res, b, 201)
	conv := decode[core.Conversation](t, b)
	res, b = f.request(t, "GET", "/v1/conversations/"+conv.ID, "key-a", "", nil)
	expect(t, res, b, 200)
	tag := res.Header.Get("ETag")
	patch := func(key, match, text string) (*http.Response, []byte) {
		req, _ := http.NewRequest("PATCH", f.url+"/v1/conversations/"+conv.ID, bytes.NewBufferString(text))
		req.Header.Set("Authorization", "Bearer key-a")
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("Content-Type", "application/merge-patch+json")
		if match != "" {
			req.Header.Set("If-Match", match)
		}
		res, e := f.client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res, raw
	}
	res, b = patch("patch", "", `{"title":"renamed"}`)
	expect(t, res, b, 428)
	res, b = patch("patch", tag, `{"title":"renamed"}`)
	expect(t, res, b, 200)
	res, b = patch("patch", tag, `{"title":"renamed"}`)
	expect(t, res, b, 200)
	res, b = patch("stale", tag, `{"title":"stale"}`)
	expect(t, res, b, 412)
	res, b = f.request(t, "POST", "/v1/conversations/"+conv.ID+"/runs", "key-a", "run", `{"source_request_id":"one","input":{"content":[{"type":"text","text":"go"}]}}`)
	expect(t, res, b, 202)
	run := decode[core.Run](t, b)
	if done := f.terminal(t, run.ID); done.Status != "succeeded" {
		t.Fatal(done)
	}
	for _, path := range []string{"/admin/v1/tenants/a/runs/" + run.ID + "/model-attempts", "/admin/v1/tenants/a/runs/" + run.ID + "/tool-invocations"} {
		res, b = f.request(t, "GET", path, "admin-key", "", nil)
		expect(t, res, b, 200)
		if strings.Contains(string(b), "private-") {
			t.Fatal("private execution data leaked", string(b))
		}
		if strings.HasSuffix(path, "/model-attempts") {
			var attemptPage struct {
				Items []struct {
					Boundary struct {
						LastMessageSeq string `json:"last_message_seq"`
					} `json:"context_boundary"`
				} `json:"items"`
			}
			json.Unmarshal(b, &attemptPage)
			if len(attemptPage.Items) == 0 || attemptPage.Items[0].Boundary.LastMessageSeq == "" {
				t.Fatal("attempt context boundary missing", string(b))
			}
		}

	}
	res, b = f.request(t, "GET", "/v1/runs/"+run.ID+"/tool-invocations", "key-a", "", nil)
	var list struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	json.Unmarshal(b, &list)
	if len(list.Items) != 1 {
		t.Fatal(string(b))
	}
	id := list.Items[0].ID
	for _, path := range []string{"/admin/v1/tenants/a/tool-invocations/" + id, "/admin/v1/tenants/a/tool-invocations/" + id + "/logs"} {
		res, b = f.request(t, "GET", path, "admin-key", "", nil)
		expect(t, res, b, 200)
		if strings.Contains(string(b), "private-") {
			t.Fatal(string(b))
		}
	}
	res, b = f.request(t, "GET", "/v1/tool-invocations/"+id, "key-b", "", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/workspaces", "admin-key", "", nil)
	expect(t, res, b, 200)
	res, b = f.request(t, "GET", "/v1/conversations/"+conv.ID, "key-a", "", nil)
	tag = res.Header.Get("ETag")
	res, b = patch("archive", tag, `{"status":"archived"}`)
	expect(t, res, b, 200)
	res, b = f.request(t, "POST", "/v1/conversations/"+conv.ID+"/runs", "key-a", "archived-run", `{"source_request_id":"two","input":{"content":[{"type":"text","text":"go"}]}}`)
	expect(t, res, b, 409)
}
