//go:build linux || darwin

package environment

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"os/exec"
	"path/filepath"
	"time"
)

func (l *Local) MCPCommand(ctx context.Context, tenant, conversation string, s core.MCPServer) (*exec.Cmd, func(), error) {
	if len(s.Command) == 0 || !filepath.IsAbs(s.Command[0]) {
		return nil, nil, core.Invalid("INVALID_MCP_COMMAND", "local MCP requires an absolute executable path")
	}
	v := core.ToolInvocation{ID: core.NewID("mcp"), TenantID: tenant, ConversationID: conversation, RunID: "mcp-session", ToolCall: core.ToolCall{Name: "shell", Arguments: `{"command":"true"}`}}
	cfg := core.AgentConfig{TenantID: tenant, Execution: s.Execution}
	if e := l.Prepare(ctx, v, cfg); e != nil {
		return nil, nil, e
	}
	env, _, e := l.processEnv(ctx, tenant, s.Execution)
	if e != nil {
		return nil, nil, e
	}
	workspace, _, _ := l.locations(v)
	session, stop := context.WithCancel(ctx)
	cmd := localCommand(session, s.Command, workspace, env)
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 3 * time.Second
	return cmd, stop, nil
}
