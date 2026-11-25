package tools_test

import (
	"context"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/tools"
)

type executor struct{ name string }

func (e executor) Definitions(core.AgentConfig) []core.ToolDefinition {
	return []core.ToolDefinition{{Name: e.name}}
}
func (executor) Prepare(context.Context, core.ToolInvocation, core.AgentConfig) error { return nil }
func (e executor) Execute(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Stdout: e.name}, nil
}
func (executor) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Canceled: true}, nil
}
func TestRouterRejectsDuplicatesAndRoutesStableNames(t *testing.T) {
	r := tools.New(executor{"shell"}, executor{"skill_read"})
	cfg := core.AgentConfig{}
	if e := r.Validate(cfg); e != nil {
		t.Fatal(e)
	}
	result, e := r.Execute(context.Background(), core.ToolInvocation{ToolCall: core.ToolCall{Name: "skill_read"}}, cfg)
	if e != nil || result.Stdout != "skill_read" {
		t.Fatal(result, e)
	}
	if e := tools.New(executor{"shell"}, executor{"shell"}).Validate(cfg); e == nil {
		t.Fatal("ambiguous tool registered")
	}
	if _, e = r.Execute(context.Background(), core.ToolInvocation{ToolCall: core.ToolCall{Name: "missing"}}, cfg); e == nil {
		t.Fatal("unknown tool routed")
	}
}
