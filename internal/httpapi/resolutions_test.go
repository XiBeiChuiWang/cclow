package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

type uncertainExecutor struct {
	calls      atomic.Int32
	identities chan string
}

func (*uncertainExecutor) Definitions(core.AgentConfig) []core.ToolDefinition {
	return []core.ToolDefinition{{Name: "business", Parameters: []byte(`{"type":"object"}`)}}
}
func (*uncertainExecutor) Prepare(context.Context, core.ToolInvocation, core.AgentConfig) error {
	return nil
}
func (e *uncertainExecutor) Execute(_ context.Context, v core.ToolInvocation, _ core.AgentConfig) (core.ToolResult, error) {
	e.identities <- v.ExecutionID()
	if e.calls.Add(1) == 1 {
		return core.ToolResult{}, core.Conflict("EXECUTION_UNKNOWN", "response lost")
	}
	return core.ToolResult{ExitCode: 0, Stdout: "retry confirmed"}, nil
}
func (*uncertainExecutor) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{}, core.Conflict("EXECUTION_UNKNOWN", "unconfirmed cancellation")
}
func attention(t *testing.T, f *fixture, id string) core.Run {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		v, e := f.store.GetRun(t.Context(), "a", id)
		if e != nil {
			t.Fatal(e)
		}
		if v.Status == "needs_attention" {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatal("task never paused", v)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
func resolutionRequest(t *testing.T, f *fixture, key, run, tag, id string, cmd core.ResolutionCommand) (*http.Response, []byte) {
	t.Helper()
	raw, _ := json.Marshal(cmd)
	req, _ := http.NewRequest("POST", f.url+"/admin/v1/tenants/a/runs/"+run+"/resolutions", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", id)
	if tag != "" {
		req.Header.Set("If-Match", tag)
	}
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}
func TestExplicitResolutionHTTPDoesNotAutomaticallyReplay(t *testing.T) {
	for _, action := range []string{"confirm_result", "authorize_retry", "terminate"} {
		t.Run(action, func(t *testing.T) {
			executor := &uncertainExecutor{identities: make(chan string, 8)}
			model := provider(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
				last := q.Messages[len(q.Messages)-1]
				if last.Role == "tool" || last.Content == "follow-up" {
					return core.ModelResponse{Text: "done", FinishReason: "stop"}, nil
				}
				return core.ModelResponse{FinishReason: "tool_calls", ToolCalls: []core.ToolCall{{ID: "call", Name: "business", Arguments: `{}`}}}, nil
			})
			f := setupConfigured(t, model, func(c *config.Config) { c.AccessKeys[2].Purpose = "app_runtime" }, func(*artifact.Local) core.ToolExecutor { return executor })
			conv := f.conversation(t, "key-a", "binding", "")
			run := f.submit(t, conv, "key-a", "first")
			paused := attention(t, f, run.ID)
			if paused.AttentionSince == nil {
				t.Fatal("pause timestamp missing")
			}
			time.Sleep(30 * time.Millisecond)
			if executor.calls.Load() != 1 {
				t.Fatal("uncertain execution retried automatically")
			}
			tools, e := f.store.ToolInvocationViews(t.Context(), "a", run.ID, paused.Status, core.ListOptions{})
			if e != nil || len(tools.Items) != 1 {
				t.Fatal(tools, e)
			}
			res, b := f.request(t, "GET", "/v1/runs/"+run.ID, "key-a", "", nil)
			expect(t, res, b, 200)
			tag := res.Header.Get("ETag")
			cmd := core.ResolutionCommand{Action: action, InvocationID: tools.Items[0].ID, Reason: "Business CLI verified the chosen reconciliation"}
			if action == "confirm_result" {
				cmd.Result = &core.ToolResult{Stdout: "confirmed outside", ExitCode: 0}
			}
			res, b = resolutionRequest(t, f, "narrow", run.ID, tag, "forbidden", cmd)
			expect(t, res, b, 403)
			res, b = resolutionRequest(t, f, "admin-key", run.ID, "", "missing-tag", cmd)
			expect(t, res, b, 428)
			res, b = resolutionRequest(t, f, "admin-key", run.ID, tag, "resolve", cmd)
			expect(t, res, b, 202)
			op := decode[core.Operation](t, b)
			if op.Status != "succeeded" {
				t.Fatal(op)
			}
			expected := "succeeded"
			if action == "terminate" {
				expected = "canceled"
			}
			if result := f.terminal(t, run.ID); result.Status != expected || result.PausedMilliseconds < 20 {
				t.Fatal(result)
			}
			wanted := int32(1)
			if action == "authorize_retry" {
				wanted = 2
			}
			if executor.calls.Load() != wanted {
				t.Fatal(executor.calls.Load())
			}
			old := <-executor.identities
			if wanted == 2 {
				if next := <-executor.identities; next == old {
					t.Fatal("explicit retry reused old execution identity")
				}
			}
			res, b = f.request(t, "GET", "/admin/v1/tenants/a/runs/"+run.ID+"/resolutions", "admin-key", "", nil)
			expect(t, res, b, 200)
			if len(decode[core.Page[core.Resolution]](t, b).Items) != 1 {
				t.Fatal(string(b))
			}
		})
	}
}
