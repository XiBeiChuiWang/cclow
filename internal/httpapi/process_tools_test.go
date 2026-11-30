package httpapi_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/XiBeiChuiWang/cclow/internal/processtool"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestRealDockerAgentDiscoversAndCallsDeclaredProcess(t *testing.T) {
	socket := os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if socket == "" {
		t.Skip("requires Docker")
	}
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(root, 0700)
	root, e = os.MkdirTemp(root, "agent-process-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	var verified atomic.Bool
	model := provider(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Messages[len(q.Messages)-1].Role == "tool" {
			var result core.ToolResult
			if json.Unmarshal([]byte(q.Messages[len(q.Messages)-1].Content), &result) != nil || result.Error != nil {
				return core.ModelResponse{}, core.Invalid("PROCESS_MISSING", "no confirmed process result")
			}
			var data struct {
				Total int `json:"total"`
			}
			json.Unmarshal(result.Data, &data)
			if data.Total != 6 {
				return core.ModelResponse{}, core.Invalid("PROCESS_INVALID", "wrong process result")
			}
			verified.Store(true)
			return core.ModelResponse{Text: "total 6", FinishReason: "stop"}, nil
		}
		if len(q.Tools) != 1 || q.Tools[0].Route.Adapter != "process" {
			return core.ModelResponse{}, core.Invalid("PROCESS_MISSING", "process declaration not visible")
		}
		return core.ModelResponse{FinishReason: "tool_calls", ToolCalls: []core.ToolCall{{ID: "process", Name: q.Tools[0].Name, Arguments: `{"numbers":[1,2,3]}`}}}, nil
	})
	f := setupConfigured(t, model, func(cfg *config.Config) {
		cfg.Environment.DataRoot = root
		cfg.Tenants[0].Environments = []config.EnvironmentProfile{{ID: "python", ExecutionConfig: core.ExecutionConfig{Image: os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE"), UID: os.Getuid(), GID: os.Getgid(), MemoryMiB: 128, CPUMillis: 500, PIDs: 32, Network: "none", TimeoutSeconds: 5}}}
		cfg.Tenants[0].ProcessTools = []core.ProcessTool{{ID: "sum", Name: "sum", Description: "sum numbers", EnvironmentID: "python", Command: []string{"/usr/local/bin/python3", "-c", "import json,sys; x=json.load(sys.stdin); print(json.dumps({'total':sum(x['numbers'])}))"}, InputSchema: json.RawMessage(`{"type":"object","properties":{"numbers":{"type":"array","items":{"type":"number"}}},"required":["numbers"]}`), OutputSchema: json.RawMessage(`{"type":"object","required":["total"],"properties":{"total":{"type":"number"}}}`)}}
	}, func(files *artifact.Local) core.ToolExecutor {
		d, e := environment.NewDocker(environment.Options{DataRoot: root, Socket: socket, Artifacts: files})
		if e != nil {
			t.Fatal(e)
		}
		return &trackedProcess{Adapter: processtool.New(d), t: t}
	})
	conv := f.conversation(t, "key-a", "binding", "")
	run := f.submit(t, conv, "key-a", "declared-process")
	if done := f.terminal(t, run.ID); done.Status != "succeeded" || !verified.Load() {
		t.Fatal(done)
	}
}

type trackedProcess struct {
	*processtool.Adapter
	t *testing.T
}

func (p *trackedProcess) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	e := p.Adapter.Prepare(ctx, v, cfg)
	p.t.Cleanup(func() { p.Adapter.RemoveTask(context.Background(), v, cfg) })
	return e
}
