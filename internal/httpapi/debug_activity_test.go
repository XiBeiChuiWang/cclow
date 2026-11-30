package httpapi_test

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
)

type heldDebugTool struct {
	core.ToolExecutor
	release <-chan struct{}
}

func (h heldDebugTool) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	select {
	case <-h.release:
		return h.ToolExecutor.Execute(ctx, v, cfg)
	case <-ctx.Done():
		return core.ToolResult{}, ctx.Err()
	}
}

func TestDebugActivityShowsStartedCommandAndWorkspaceResult(t *testing.T) {
	release := make(chan struct{})
	root := t.TempDir()
	f := setupConfigured(t, provider(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Messages[len(q.Messages)-1].Role == "tool" {
			if strings.Contains(q.Messages[len(q.Messages)-1].Content, "workspace_changes") {
				t.Error("admin diagnostics reached model input")
			}
			return core.ModelResponse{Text: "Done.", FinishReason: "stop"}, nil
		}
		return core.ModelResponse{FinishReason: "tool_calls", ToolCalls: []core.ToolCall{{
			ID: "script", Name: "shell", Arguments: `{"command":"printf tracked > report.txt; printf ready"}`,
		}}}, nil
	}), func(cfg *config.Config) {
		cfg.Environment.DataRoot = root
		cfg.Environment.EnabledDrivers = []string{"local"}
		cfg.Tenants[0].Execution = &core.ExecutionConfig{Driver: "local", TimeoutSeconds: 5}
	}, func(*artifact.Local) core.ToolExecutor {
		local, err := environment.NewLocal(environment.Options{DataRoot: root})
		if err != nil {
			t.Fatal(err)
		}
		return heldDebugTool{ToolExecutor: local, release: release}
	})
	debug := debugConversation(t, f, "activity-debug")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "GET", f.url+"/admin/v1/tenants/a/conversations/"+debug.ID+"/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer admin-key")
	stream, err := f.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	res, raw := f.request(t, "POST", "/admin/v1/tenants/a/debug/conversations/"+debug.ID+"/runs", "admin-key", "activity-run", `{"source_request_id":"activity","input":{"content":[{"type":"text","text":"Write a report"}]}}`)
	expect(t, res, raw, 202)
	run := decode[core.Run](t, raw)
	scan := bufio.NewScanner(stream.Body)
	for scan.Scan() {
		if scan.Text() == "event: tool.invocation_started" {
			break
		}
	}
	if scan.Text() != "event: tool.invocation_started" {
		t.Fatalf("missing start event: %v", scan.Err())
	}
	path := "/admin/v1/tenants/a/runs/" + run.ID + "/tool-invocations"
	res, running := f.request(t, "GET", path, "admin-key", "", nil)
	close(release)
	expect(t, res, running, 200)
	attempts := decode[core.Page[core.ToolInvocationView]](t, running).Items
	if len(attempts) != 1 || attempts[0].Trace == nil ||
		attempts[0].Trace.Command != "printf tracked > report.txt; printf ready" ||
		attempts[0].State != "running" {
		t.Fatalf("command not visible during execution: %s", running)
	}
	if done := f.adminTerminal(t, run.ID); done.Status != "succeeded" {
		t.Fatal(done)
	}
	res, completed := f.request(t, "GET", path, "admin-key", "", nil)
	expect(t, res, completed, 200)
	for _, detail := range []string{`"stdout":"ready"`, `"path":"report.txt"`, `"change":"created"`, `"exit_code":0`} {
		if !strings.Contains(string(completed), detail) {
			t.Fatalf("missing %s in debug result: %s", detail, completed)
		}
	}
	res, raw = f.request(t, "GET", "/v1/runs/"+run.ID+"/tool-invocations", "key-a", "", nil)
	expect(t, res, raw, 404)
}
