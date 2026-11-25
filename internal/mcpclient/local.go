package mcpclient

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"time"
)

func (m *Manager) localTransport(cfg core.AgentConfig, conversation string, s core.MCPServer) (mcp.Transport, func(), error) {
	docker, e := environment.NewDocker(environment.Options{Secrets: m.options.Secrets, DataRoot: m.options.DataRoot, Socket: m.options.DockerSocket, DockerBinary: m.options.DockerBinary})
	if e != nil {
		return nil, nil, unavailable()
	}
	cmd, cleanup, e := docker.MCPCommand(m.ctx, cfg.TenantID, conversation, s)
	if e != nil {
		return nil, nil, e
	}
	return &mcp.CommandTransport{Command: cmd, TerminateDuration: time.Second}, cleanup, nil
}
