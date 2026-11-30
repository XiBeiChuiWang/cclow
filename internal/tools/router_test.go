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

type dynamic struct{ executor }

func (dynamic) Definitions(core.AgentConfig) []core.ToolDefinition { return nil }
func (dynamic) Owns(name string) bool                              { return name == "mcp_example" }
func (dynamic) ResolveDefinitions(context.Context, core.AgentConfig, string) ([]core.ToolDefinition, error) {
	return []core.ToolDefinition{{Name: "mcp_example", Route: &core.ToolRoute{Adapter: "mcp", ServerID: "docs", Name: "lookup"}}}, nil
}
func TestDynamicDeclarationsAndStableRouting(t *testing.T) {
	r := tools.New(dynamic{executor{""}})
	defs, e := r.ResolveDefinitions(context.Background(), core.AgentConfig{}, "conv")
	if e != nil || len(defs) != 1 || defs[0].Route.Name != "lookup" {
		t.Fatal(defs, e)
	}
	if _, e = r.Execute(context.Background(), core.ToolInvocation{ToolCall: core.ToolCall{Name: "mcp_example"}, Definition: defs[0]}, core.AgentConfig{}); e != nil {
		t.Fatal(e)
	}
}
