// Package tools combines adapters without letting one silently replace another.
package tools

import (
	"context"
	"fmt"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type Router struct{ executors []core.ToolExecutor }

func New(executors ...core.ToolExecutor) *Router {
	r := &Router{}
	for _, e := range executors {
		if e != nil {
			r.executors = append(r.executors, e)
		}
	}
	return r
}
func (r *Router) Validate(cfg core.AgentConfig) error {
	seen := map[string]bool{}
	for _, e := range r.executors {
		for _, d := range e.Definitions(cfg) {
			if d.Name == "" || seen[d.Name] {
				return fmt.Errorf("duplicate or empty tool name")
			}
			seen[d.Name] = true
		}
	}
	return nil
}
func (r *Router) Definitions(cfg core.AgentConfig) []core.ToolDefinition {
	if r.Validate(cfg) != nil {
		return nil
	}
	out := []core.ToolDefinition{}
	for _, e := range r.executors {
		out = append(out, e.Definitions(cfg)...)
	}
	return out
}
func (r *Router) target(v core.ToolInvocation, cfg core.AgentConfig) (core.ToolExecutor, error) {
	if e := r.Validate(cfg); e != nil {
		return nil, e
	}
	for _, e := range r.executors {
		for _, d := range e.Definitions(cfg) {
			if d.Name == v.ToolCall.Name {
				return e, nil
			}
		}
	}
	return nil, core.Invalid("UNKNOWN_TOOL", "tool is unavailable in this Run")
}
func (r *Router) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	e, err := r.target(v, cfg)
	if err != nil {
		return err
	}
	return e.Prepare(ctx, v, cfg)
}
func (r *Router) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	e, err := r.target(v, cfg)
	if err != nil {
		return core.ToolResult{}, err
	}
	return e.Execute(ctx, v, cfg)
}
func (r *Router) Cancel(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	e, err := r.target(v, cfg)
	if err != nil {
		return core.ToolResult{}, err
	}
	return e.Cancel(ctx, v, cfg)
}
