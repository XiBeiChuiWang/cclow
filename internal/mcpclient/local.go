package mcpclient

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (m *Manager) localTransport(core.AgentConfig, string, core.MCPServer) (mcp.Transport, func(), error) {
	return nil, nil, unavailable()
}
