package processtool_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/XiBeiChuiWang/cclow/internal/processtool"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (*processtool.Adapter, *environment.Docker, core.AgentConfig) {
	t.Helper()
	socket := os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if socket == "" {
		t.Skip("requires Docker")
	}
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(root, 0700)
	root, e = os.MkdirTemp(root, "process-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	docker, e := environment.NewDocker(environment.Options{DataRoot: root, Socket: socket})
	if e != nil {
		t.Fatal(e)
	}
	x := core.ExecutionConfig{Image: os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE"), UID: os.Getuid(), GID: os.Getgid(), Network: "none", MemoryMiB: 128, CPUMillis: 500, PIDs: 32, TimeoutSeconds: 3}
	tool := core.ProcessTool{ID: "sum", Name: "sum", Description: "sum numbers", EnvironmentID: "python", Command: []string{"/usr/local/bin/python3", "-c", "import sys,json; x=json.load(sys.stdin); print(json.dumps({'total':sum(x['numbers'])}))"}, InputSchema: json.RawMessage(`{"type":"object","properties":{"numbers":{"type":"array","items":{"type":"number"}}},"required":["numbers"],"additionalProperties":false}`), OutputSchema: json.RawMessage(`{"type":"object","properties":{"total":{"type":"number"}},"required":["total"],"additionalProperties":false}`)}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "api", ProcessTools: []core.BoundProcessTool{{Tool: tool, Execution: x}}}
	return processtool.New(docker), docker, cfg
}
func TestProcessJSONInputOutputAndRecoveryDoNotReplay(t *testing.T) {
	adapter, docker, cfg := fixture(t)
	defs := adapter.Definitions(cfg)
	if len(defs) != 1 || defs[0].Route.Adapter != "process" {
		t.Fatal(defs)
	}
	v := core.ToolInvocation{ID: core.NewID("process"), TenantID: "a", ConversationID: "conv", RunID: "run", Definition: defs[0], ToolCall: core.ToolCall{ID: "call", Name: defs[0].Name, Arguments: `{"numbers":[1,2,3]}`}}
	if e := adapter.Prepare(t.Context(), v, cfg); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { adapter.RemoveTask(context.Background(), v, cfg) })
	result, e := adapter.Execute(t.Context(), v, cfg)
	var output struct {
		Total int `json:"total"`
	}
	decodeErr := json.Unmarshal(result.Data, &output)
	if e != nil || result.Error != nil || decodeErr != nil || output.Total != 6 {
		t.Fatal(result, e, decodeErr)
	}
	v.StartAuthorized = true
	recovered, e := adapter.Execute(t.Context(), v, cfg)
	if e != nil || string(recovered.Data) != string(result.Data) {
		t.Fatal("completed process replay changed output", recovered, e)
	}
	missing := v
	missing.ID = core.NewID("missing")
	if _, e = adapter.Execute(t.Context(), missing, cfg); core.AsError(e).Code != "EXECUTION_UNKNOWN" {
		t.Fatal("missing recovered process restarted", e)
	}
	invalid := v
	invalid.ID = core.NewID("bad")
	invalid.StartAuthorized = false
	invalid.ToolCall.Arguments = `{"numbers":"bad"}`
	if e = adapter.Prepare(t.Context(), invalid, cfg); core.AsError(e).Code != "INVALID_TOOL_ARGUMENTS" {
		t.Fatal("invalid schema started", e)
	}
	_ = docker
}
func TestProcessOutputSchemaFailureIsConfirmed(t *testing.T) {
	adapter, _, cfg := fixture(t)
	cfg.ProcessTools[0].Tool.OutputSchema = json.RawMessage(`{"type":"string"}`)
	defs := adapter.Definitions(cfg)
	v := core.ToolInvocation{ID: core.NewID("output"), TenantID: "a", ConversationID: "conv", RunID: "run", Definition: defs[0], ToolCall: core.ToolCall{ID: "call", Name: defs[0].Name, Arguments: `{"numbers":[1]}`}}
	if e := adapter.Prepare(t.Context(), v, cfg); e != nil {
		t.Fatal(e)
	}
	defer adapter.RemoveTask(context.Background(), v, cfg)
	result, e := adapter.Execute(t.Context(), v, cfg)
	if e != nil || result.Error == nil || result.Error.Code != "PROCESS_OUTPUT_SCHEMA_INVALID" {
		t.Fatal(result, e)
	}
}

func TestProcessInputPreservesLargeIntegerJSON(t *testing.T) {
	adapter, _, cfg := fixture(t)
	defs := adapter.Definitions(cfg)
	v := core.ToolInvocation{ID: core.NewID("integer"), TenantID: "a", ConversationID: "conv", RunID: "run", Definition: defs[0], ToolCall: core.ToolCall{ID: "call", Name: defs[0].Name, Arguments: `{"numbers":[9007199254740993,1]}`}}
	if e := adapter.Prepare(t.Context(), v, cfg); e != nil {
		t.Fatal(e)
	}
	defer adapter.RemoveTask(context.Background(), v, cfg)
	result, e := adapter.Execute(t.Context(), v, cfg)
	if e != nil || result.Error != nil || !strings.Contains(string(result.Data), "9007199254740994") {
		t.Fatal("stdin integer precision was lost", result, e)
	}
}
