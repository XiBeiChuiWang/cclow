package control_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestResourceChecksDiscoverWithoutBusinessCalls(t *testing.T) {
	var business, token, search atomic.Int32
	server := mcp.NewServer(&mcp.Implementation{Name: "check-fixture", Version: "1"}, nil)
	server.AddTool(&mcp.Tool{Name: "mutate", Description: "Never invoked by checks", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		business.Add(1)
		return &mcp.CallToolResult{}, nil
	})
	mcphost := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{JSONResponse: true}))
	defer mcphost.Close()
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			token.Add(1)
			w.Write([]byte(`{"code":0,"tenant_access_token":"never-return-token","expire":60}`))
		case "/search":
			search.Add(1)
			var req core.RetrievalRequest
			json.NewDecoder(r.Body).Decode(&req)
			if req.TenantScope != "a" || len(req.SourceIDs) != 1 || req.SourceIDs[0] != "private-a" || req.TopK != 1 {
				t.Error(req)
			}
			w.Write([]byte(`{"hits":[]}`))
		default:
			business.Add(1)
			w.WriteHeader(500)
		}
	}))
	defer host.Close()
	root := t.TempDir()
	skill := filepath.Join(root, "skill")
	os.Mkdir(skill, 0700)
	os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: example\ndescription: check skill\n---\nUse the CLI."), 0600)
	t.Setenv("CHECK_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("MODEL", "model-key")
	t.Setenv("APP_SECRET", "feishu-key")
	t.Setenv("VERIFY", "verify")
	t.Setenv("WEBHOOK", "hook")
	t.Setenv("SEARCH", "search-key")
	cfg := &config.Config{MasterKeyEnv: "CHECK_MASTER", Environment: config.Environment{DataRoot: root}, Database: config.Database{DSNEnv: "DB"}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "model", Endpoint: host.URL, ModelID: "model", APIKeyEnv: "MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "model"}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}, {ID: "feishu", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{AppID: "app", APIBase: host.URL, AppSecretEnv: "APP_SECRET", VerificationTokenEnv: "VERIFY", GroupPolicy: "all"}}, {ID: "webhook", Kind: "webhook", AgentID: "agent", Webhook: &core.WebhookIngress{Keys: map[string]string{"one": "WEBHOOK"}}}}, MCPServers: []core.MCPServer{{ID: "server", Transport: "http", Endpoint: mcphost.URL, TimeoutSeconds: 2}}, KnowledgeSources: []core.KnowledgeSource{{ID: "source", Endpoint: host.URL + "/search", APIKeyEnv: "SEARCH", SourceIDs: []string{"private-a"}, TopK: 1}}, Skills: []core.SkillSource{{Path: skill, Alias: "skill"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	manager, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	runner, e := control.NewCheckRunner(t.Context(), manager)
	if e != nil {
		t.Fatal(e)
	}
	defer runner.Close()
	for _, target := range [][2]string{{"mcp-servers", "server"}, {"knowledge-sources", "source"}, {"channel-bindings", "feishu"}, {"channel-bindings", "webhook"}, {"skills", "skill"}} {
		t.Run(target[0]+target[1], func(t *testing.T) {
			op, _, e := manager.CreateCheck(t.Context(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "admin"}, target[0], target[1], core.CheckCommand{}, core.NewID("key"))
			if e != nil {
				t.Fatal(e)
			}
			job, e := s.ClaimCheck(t.Context(), "worker", time.Minute)
			if e != nil || job == nil {
				t.Fatal(job, e)
			}
			out, e := runner.Run(t.Context(), *job)
			if e != nil {
				t.Fatal(e)
			}
			raw, _ := json.Marshal(out)
			if bytes.Contains(raw, []byte("never-return-token")) {
				t.Fatal("token leaked")
			}
			if e = s.CompleteCheck(t.Context(), *job, out, nil); e != nil {
				t.Fatal(op, e)
			}
		})
	}
	if token.Load() != 1 || search.Load() != 1 || business.Load() != 0 {
		t.Fatal(token.Load(), search.Load(), business.Load())
	}
	cache, e := s.GetCapabilityCache(t.Context(), "a", "mcp-servers", "server")
	if e != nil || len(cache.Data) < 10 {
		t.Fatal(cache, e)
	}
}
func TestRealEnvironmentConnectivityCheck(t *testing.T) {
	socket := os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if socket == "" {
		t.Skip("Docker required")
	}
	t.Setenv("CHECK_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(root, 0700)
	root, e = os.MkdirTemp(root, "check-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	cfg := &config.Config{MasterKeyEnv: "CHECK_MASTER", Environment: config.Environment{DataRoot: root, DockerSocket: socket}, Database: config.Database{DSNEnv: "DB"}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "model", Endpoint: "https://example.com", ModelID: "model", APIKeyEnv: "MODEL"}}, Environments: []config.EnvironmentProfile{{ID: "sandbox", ExecutionConfig: core.ExecutionConfig{Image: os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE"), Network: "none", UID: os.Getuid(), GID: os.Getgid(), MemoryMiB: 128, CPUMillis: 1000, PIDs: 32, TimeoutSeconds: 5}}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "model"}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.Migrate(t.Context())
	m, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	op, _, e := m.CreateCheck(t.Context(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "admin"}, "environments", "sandbox", core.CheckCommand{}, "check")
	if e != nil {
		t.Fatal(e)
	}
	r, e := control.NewCheckRunner(t.Context(), m)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	j, e := s.ClaimCheck(t.Context(), "worker", time.Minute)
	if e != nil || j == nil {
		t.Fatal(j, e)
	}
	out, e := r.Run(t.Context(), *j)
	if e != nil || out["isolated_execution"] != true {
		t.Fatal(op, out, e)
	}
}
