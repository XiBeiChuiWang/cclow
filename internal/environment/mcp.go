package environment

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

// MCPCommand starts only the trusted Docker client on the host. The configured
// server executable and every argument run inside the managed container.
func (d *Docker) MCPCommand(ctx context.Context, tenant, conversation string, s core.MCPServer) (*exec.Cmd, func(), error) {
	if tenant == "" || conversation == "" || s.Execution == nil || len(s.Command) == 0 || !strings.HasPrefix(s.Command[0], "/") {
		return nil, nil, core.Invalid("INVALID_MCP_COMMAND", "local MCP requires an absolute container command")
	}
	binary := d.binary
	if binary == "" {
		binary = "docker"
	}
	binary, e := exec.LookPath(binary)
	if e != nil {
		return nil, nil, core.Invalid("DOCKER_CLIENT_UNAVAILABLE", "local MCP requires the Docker CLI")
	}
	v := core.ToolInvocation{TenantID: tenant, ConversationID: conversation, RunID: "mcp-session", ID: core.NewID("mcp"), ToolCall: core.ToolCall{Name: s.ID, Arguments: `{}`}}
	cfg := core.AgentConfig{TenantID: tenant, Execution: s.Execution}
	definition, e := d.containerDefinition(ctx, v, cfg)
	if e != nil {
		return nil, nil, e
	}
	definition["Entrypoint"] = s.Command[:1]
	definition["Cmd"] = s.Command[1:]
	definition["AttachStdin"] = true
	definition["OpenStdin"] = true
	definition["StdinOnce"] = true
	host := definition["HostConfig"].(map[string]any)
	host["AutoRemove"] = true
	labels := definition["Labels"].(map[string]string)
	labels["cclow.mcp_server"] = s.ID
	clientRoot := filepath.Join(d.root, "docker-client")
	if e = os.MkdirAll(clientRoot, 0700); e != nil {
		return nil, nil, e
	}
	// Empty, task-owned Docker configuration avoids host credential helpers/plugins.
	if e = os.WriteFile(filepath.Join(clientRoot, "config.json"), []byte("{}\n"), 0600); e != nil {
		return nil, nil, e
	}
	name := taskName(v)
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			call, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			status, raw, e := d.request(call, "GET", "/v1.47/containers/"+name+"/json", nil)
			if e != nil || status == 404 {
				return
			}
			var current containerInfo
			if status != 200 || json.Unmarshal(raw, &current) != nil {
				return
			}
			for k, want := range labels {
				if current.Config.Labels[k] != want {
					return
				}
			}
			_, _, _ = d.request(call, "DELETE", "/v1.47/containers/"+name+"?force=true&v=true", nil)
		})
	}
	status, _, e := d.request(ctx, "POST", "/v1.47/containers/create?name="+url.QueryEscape(name), definition)
	if e != nil || status != 201 {
		cleanup()
		return nil, nil, unavailable()
	}
	socket := d.socket
	if socket == "" {
		socket = "/var/run/docker.sock"
	}
	cmd := exec.CommandContext(ctx, binary, "--host", "unix://"+socket, "--config", clientRoot, "start", "--attach", "--interactive", name)
	cmd.Env = []string{"HOME=" + clientRoot, "PATH=/usr/bin:/bin"}
	cmd.Dir = clientRoot
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 3 * time.Second
	if strings.Contains(strings.Join(cmd.Args, "\x00"), "\n") {
		cleanup()
		return nil, nil, fmt.Errorf("invalid Docker client command")
	}
	return cmd, cleanup, nil
}
