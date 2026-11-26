package environment

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os/exec"
)

type Driver interface {
	core.ToolExecutor
	RemoveTask(context.Context, core.ToolInvocation, core.AgentConfig) error
	MCPCommand(context.Context, string, string, core.MCPServer) (*exec.Cmd, func(), error)
}

// Executor enforces deployment policy even for configurations pinned by old runs.
type Executor struct{ drivers map[string]Driver }

func NewExecutor(o Options, enabled []string) (*Executor, error) {
	if enabled == nil {
		enabled = []string{"docker"}
	}
	out := &Executor{drivers: map[string]Driver{}}
	for _, name := range enabled {
		if out.drivers[name] != nil {
			return nil, core.Invalid("INVALID_EXECUTION_DRIVER", "duplicate execution driver")
		}
		var driver Driver
		var e error
		switch name {
		case "docker":
			driver, e = NewDocker(o)
		case "local":
			driver, e = NewLocal(o)
		default:
			return nil, core.Invalid("INVALID_EXECUTION_DRIVER", "unsupported execution driver")
		}
		if e != nil {
			return nil, e
		}
		out.drivers[name] = driver
	}
	return out, nil
}
func (e *Executor) driver(x *core.ExecutionConfig) (Driver, error) {
	if x == nil {
		return nil, core.NotFound()
	}
	d := e.drivers[core.ExecutionDriver(x)]
	if d == nil {
		return nil, core.Invalid("EXECUTION_DRIVER_DISABLED", "execution driver is not enabled by deployment")
	}
	return d, nil
}
func (e *Executor) Definitions(cfg core.AgentConfig) []core.ToolDefinition {
	d, err := e.driver(cfg.Execution)
	if err != nil {
		return nil
	}
	return d.Definitions(cfg)
}
func (e *Executor) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	d, err := e.driver(cfg.Execution)
	if err != nil {
		return err
	}
	return d.Prepare(ctx, v, cfg)
}
func (e *Executor) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	d, err := e.driver(cfg.Execution)
	if err != nil {
		return core.ToolResult{}, err
	}
	return d.Execute(ctx, v, cfg)
}
func (e *Executor) Cancel(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	d, err := e.driver(cfg.Execution)
	if err != nil {
		return core.ToolResult{}, err
	}
	return d.Cancel(ctx, v, cfg)
}
func (e *Executor) RemoveTask(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	d, err := e.driver(cfg.Execution)
	if err != nil {
		return err
	}
	return d.RemoveTask(ctx, v, cfg)
}
func (e *Executor) MCPCommand(ctx context.Context, tenant, conversation string, s core.MCPServer) (*exec.Cmd, func(), error) {
	d, err := e.driver(s.Execution)
	if err != nil {
		return nil, nil, err
	}
	return d.MCPCommand(ctx, tenant, conversation, s)
}
