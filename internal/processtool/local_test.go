//go:build linux || darwin

package processtool_test

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/XiBeiChuiWang/cclow/internal/processtool"
	"testing"
)

func TestLocalJSONCLIWithoutDocker(t *testing.T) {
	driver, err := environment.NewExecutor(environment.Options{DataRoot: t.TempDir(), Socket: "/no-docker.sock"}, []string{"local"})
	if err != nil {
		t.Fatal(err)
	}
	adapter := processtool.New(driver)
	cfg := core.AgentConfig{TenantID: "a", ProcessTools: []core.BoundProcessTool{{Tool: core.ProcessTool{ID: "echo", Name: "echo", Description: "echo JSON", EnvironmentID: "host", Command: []string{"/bin/cat"}, InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}, Execution: core.ExecutionConfig{Driver: "local", TimeoutSeconds: 3}}}}
	defs := adapter.Definitions(cfg)
	v := core.ToolInvocation{ID: "cli", TenantID: "a", ConversationID: "conv", RunID: "run", Definition: defs[0], ToolCall: core.ToolCall{Name: defs[0].Name, Arguments: `{"total":9007199254740993}`}}
	if err = adapter.Prepare(t.Context(), v, cfg); err != nil {
		t.Fatal(err)
	}
	r, err := adapter.Execute(t.Context(), v, cfg)
	if err != nil || r.Error != nil || string(r.Data) != `{"total":9007199254740993}` {
		t.Fatal(r, err)
	}
	v.StartAuthorized = true
	r, err = adapter.Execute(t.Context(), v, cfg)
	if err != nil || r.Error != nil {
		t.Fatal(r, err)
	}
}
