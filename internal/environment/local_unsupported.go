//go:build !linux && !darwin

package environment

import (
	"context"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os/exec"
)

type Local struct{}

func NewLocal(Options) (*Local, error) {
	return nil, fmt.Errorf("local execution supports Linux and macOS only")
}
func (*Local) Definitions(core.AgentConfig) []core.ToolDefinition { return nil }
func (*Local) Prepare(context.Context, core.ToolInvocation, core.AgentConfig) error {
	return core.Invalid("LOCAL_UNSUPPORTED", "local execution supports Linux and macOS only")
}
func (*Local) Execute(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{}, core.Invalid("LOCAL_UNSUPPORTED", "local execution supports Linux and macOS only")
}
func (*Local) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{}, core.Invalid("LOCAL_UNSUPPORTED", "local execution supports Linux and macOS only")
}
func (*Local) RemoveTask(context.Context, core.ToolInvocation, core.AgentConfig) error {
	return core.Invalid("LOCAL_UNSUPPORTED", "local execution supports Linux and macOS only")
}
func (*Local) MCPCommand(context.Context, string, string, core.MCPServer) (*exec.Cmd, func(), error) {
	return nil, nil, core.Invalid("LOCAL_UNSUPPORTED", "local execution supports Linux and macOS only")
}
