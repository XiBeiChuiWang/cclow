package mcpclient_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/mcpclient"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const localServer = `import sys,json,os
counter=0
for line in sys.stdin:
 try:
  req=json.loads(line);method=req.get('method');rid=req.get('id');result={};error=None
  if rid is None: continue
  if method=='initialize': result={'protocolVersion':'2025-11-25','capabilities':{'tools':{}},'serverInfo':{'name':'local-fixture','version':'1'}}
  elif method=='tools/list': result={'tools':[{'name':'counter','description':'Scoped process counter','inputSchema':{'type':'object'}}]}
  elif method=='tools/call':
   counter+=1
   result={'content':[{'type':'text','text':json.dumps({'counter':counter,'cli_key':os.getenv('CLI_KEY'),'platform_key':os.getenv('PLATFORM_MODEL_KEY'),'uid':os.getuid()})}]}
  elif method=='ping': pass
  else: error={'code':-32601,'message':'Method not found'}
  response={'jsonrpc':'2.0','id':rid}
  response['error' if error else 'result']=error if error else result
  print(json.dumps(response),flush=True)
 except Exception as e: print(str(e),file=sys.stderr,flush=True)
`

func localRoot(t *testing.T) string {
	t.Helper()
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(root, 0700)
	root, e = os.MkdirTemp(root, "mcp-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	return root
}
func TestLocalContinuousScopedMCPInRealDocker(t *testing.T) {
	socket := os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if socket == "" {
		t.Skip("requires real Docker")
	}
	t.Setenv("PLATFORM_MODEL_KEY", "must-not-inherit")
	t.Setenv("MCP_CLI_KEY", "allowed-key")
	m, e := mcpclient.New(context.Background(), mcpclient.Options{DataRoot: localRoot(t), DockerSocket: socket})
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	cfg := core.AgentConfig{TenantID: "a", MCPServers: []core.MCPServer{{ID: core.NewID("local"), Transport: "stdio", Command: []string{"/usr/local/bin/python3", "-u", "-c", localServer}, AllowedTools: []string{"counter"}, TimeoutSeconds: 10, Execution: &core.ExecutionConfig{Image: os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE"), UID: os.Getuid(), GID: os.Getgid(), Network: "none", MemoryMiB: 128, CPUMillis: 500, PIDs: 32, TimeoutSeconds: 10, CLIEnv: map[string]string{"CLI_KEY": "MCP_CLI_KEY"}}}}}
	defs, e := m.ResolveDefinitions(context.Background(), cfg, "conv")
	if e != nil || len(defs) != 1 {
		t.Fatal(defs, e)
	}
	for i := 1; i <= 2; i++ {
		res, e := m.Execute(context.Background(), invocation(defs[0], `{}`), cfg)
		if e != nil || res.Error != nil {
			t.Fatal(res, e)
		}
		if !strings.Contains(string(res.Data), `\"counter\": `+string(rune('0'+i))) || strings.Contains(string(res.Data), "must-not-inherit") || !strings.Contains(string(res.Data), "allowed-key") {
			t.Fatal("server was restarted or secrets escaped", string(res.Data))
		}
	}
	other, e := m.ResolveDefinitions(context.Background(), cfg, "other")
	if e != nil {
		t.Fatal(e)
	}
	v := invocation(other[0], `{}`)
	v.ConversationID = "other"
	res, e := m.Execute(context.Background(), v, cfg)
	if e != nil || !strings.Contains(string(res.Data), `\"counter\": 1`) {
		t.Fatal("cross-conversation process shared", string(res.Data), e)
	}
	m.Close()
	serverID := cfg.MCPServers[0].ID
	// Failed initialization also retires its owned, never-shared container.
	cfg.MCPServers[0].Command = []string{"/usr/local/bin/python3", "-c", "print('invalid MCP')"}
	cfg.MCPServers[0].TimeoutSeconds = 1
	failed, e := mcpclient.New(context.Background(), mcpclient.Options{DataRoot: localRoot(t), DockerSocket: socket})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = failed.ResolveDefinitions(context.Background(), cfg, "failed"); e == nil {
		t.Fatal("invalid handshake accepted")
	}
	failed.Close()
	rawContainers, e := exec.Command("docker", "--host", "unix://"+socket, "ps", "-aq", "--filter", "label=cclow.mcp_server="+serverID).CombinedOutput()
	if e != nil || len(strings.TrimSpace(string(rawContainers))) > 0 {
		t.Fatal("MCP containers leaked after close/failure", string(rawContainers), e)
	}

	// Snapshot carries references and fixed container argv only, never resolved credentials.
	raw, _ := json.Marshal(cfg)
	if strings.Contains(string(raw), "allowed-key") {
		t.Fatal("secret in Run configuration")
	}
}
