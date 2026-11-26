// Package processtool executes declared JSON programs through a deployment-approved execution driver.
package processtool

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/XiBeiChuiWang/cclow/internal/tooldefinition"
	"strings"
)

type Adapter struct{ executor environment.Driver }

func New(d environment.Driver) *Adapter { return &Adapter{d} }
func version(b core.BoundProcessTool) string {
	raw, _ := json.Marshal(b)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func declaration(tenant string, b core.BoundProcessTool) core.ToolDefinition {
	sum := sha256.Sum256([]byte(tenant + "\x00" + b.Tool.ID))
	return core.ToolDefinition{Name: "process_" + hex.EncodeToString(sum[:12]), Description: b.Tool.Name + ": " + b.Tool.Description, Parameters: b.Tool.InputSchema, Route: &core.ToolRoute{Adapter: "process", ServerID: b.Tool.ID, Name: b.Tool.Name, Kind: "process", Version: version(b)}}
}
func (a *Adapter) Owns(name string) bool { return strings.HasPrefix(name, "process_") }
func (a *Adapter) Definitions(cfg core.AgentConfig) []core.ToolDefinition {
	out := []core.ToolDefinition{}
	for _, tool := range cfg.ProcessTools {
		out = append(out, declaration(cfg.TenantID, tool))
	}
	return out
}
func (a *Adapter) bound(v core.ToolInvocation, cfg core.AgentConfig) (core.BoundProcessTool, error) {
	if v.TenantID != cfg.TenantID || v.Definition.Route == nil {
		return core.BoundProcessTool{}, core.NotFound()
	}
	for _, tool := range cfg.ProcessTools {
		d := declaration(cfg.TenantID, tool)
		if d.Name != v.ToolCall.Name {
			continue
		}
		expected, _ := json.Marshal(d)
		actual, _ := json.Marshal(v.Definition)
		if string(expected) != string(actual) {
			return tool, core.Conflict("PROCESS_DEFINITION_CHANGED", "process declaration does not match pinned configuration")
		}
		if e := tooldefinition.ValidateProcess(tool.Tool); e != nil {
			return tool, e
		}
		if e := tooldefinition.ValidateValue(tool.Tool.InputSchema, json.RawMessage(v.ToolCall.Arguments)); e != nil {
			return tool, e
		}
		return tool, nil
	}
	return core.BoundProcessTool{}, core.NotFound()
}
func transform(v core.ToolInvocation, cfg core.AgentConfig, b core.BoundProcessTool) (core.ToolInvocation, core.AgentConfig) {
	args, _ := json.Marshal(core.ProcessRequest{Command: b.Tool.Command, Input: json.RawMessage(v.ToolCall.Arguments)})
	v.ToolCall.Name = "process_exec"
	v.ToolCall.Arguments = string(args)
	cfg.Execution = &b.Execution
	return v, cfg
}
func (a *Adapter) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	b, e := a.bound(v, cfg)
	if e != nil {
		return e
	}
	v, cfg = transform(v, cfg, b)
	return a.executor.Prepare(ctx, v, cfg)
}
func (a *Adapter) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	b, e := a.bound(v, cfg)
	if e != nil {
		return core.ToolResult{}, e
	}
	v, cfg = transform(v, cfg, b)
	result, e := a.executor.Execute(ctx, v, cfg)
	if e != nil || result.Error != nil || result.ExitCode != 0 {
		return result, e
	}
	if len(b.Tool.OutputSchema) > 0 {
		if e = tooldefinition.ValidateValue(b.Tool.OutputSchema, result.Data); e != nil {
			result.Error = core.Invalid("PROCESS_OUTPUT_SCHEMA_INVALID", "process completed but output failed its schema; it was not retried")
			result.ExitCode = 1
		}
	}
	return result, nil
}
func (a *Adapter) Cancel(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	b, e := a.bound(v, cfg)
	if e != nil {
		return core.ToolResult{}, e
	}
	v, cfg = transform(v, cfg, b)
	return a.executor.Cancel(ctx, v, cfg)
}
func (a *Adapter) RemoveTask(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	b, e := a.bound(v, cfg)
	if e != nil {
		return e
	}
	v, cfg = transform(v, cfg, b)
	return a.executor.RemoveTask(ctx, v, cfg)
}
