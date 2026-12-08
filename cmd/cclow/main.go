package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/feishu"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/githubcli"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/httpapi"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/localexec"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/mcp"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/model"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/mysql"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func main() {
	if e := run(); e != nil {
		slog.Error("server stopped", "error", e)
		os.Exit(1)
	}
}
func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func loadEnvironment(name string) (bool, error) {
	f, e := os.Open(name)
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != k {
			return false, fmt.Errorf("invalid environment entry")
		}
		if len(v) >= 2 && ((v[0] == '\'' && v[len(v)-1] == '\'') || (v[0] == '"' && v[len(v)-1] == '"')) {
			v = v[1 : len(v)-1]
		}
		if _, exists := os.LookupEnv(k); !exists {
			if e = os.Setenv(k, v); e != nil {
				return false, e
			}
		}
	}
	return true, sc.Err()
}

type models struct{ responses *model.Client }

func (m models) Generate(ctx context.Context, r domain.ModelRequest, out func(string)) (domain.ModelResponse, error) {
	if r.Config.Provider == "demo" || r.Config.Protocol == "demo" {
		return (model.Demo{}).Generate(ctx, r, out)
	}
	return m.responses.Generate(ctx, r, out)
}
func run() error {
	local := flag.String("env", ".env", "optional local environment file")
	demo := flag.Bool("demo", false, "initialize deterministic example project")
	migrateOnly := flag.Bool("migrate-only", false, "apply database migrations and exit")
	flag.Parse()
	envFile := ""
	if *local != "" {
		path, e := filepath.Abs(*local)
		if e != nil {
			return e
		}
		loaded, e := loadEnvironment(path)
		if e != nil {
			return e
		}
		if loaded {
			envFile = path
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	dsn := os.Getenv("AGENT_MYSQL_DSN")
	if dsn == "" {
		return fmt.Errorf("AGENT_MYSQL_DSN is required")
	}
	var paths deploymentPaths
	if !*migrateOnly {
		var e error
		paths, e = resolveDeployment(envFile)
		if e != nil {
			return e
		}
		if e := paths.checkConsole(); e != nil {
			return e
		}
		transport, e := egressTransport(http.DefaultTransport.(*http.Transport),
			os.Getenv("AGENT_HTTPS_PROXY_URL"), os.Getenv("AGENT_HTTPS_PROXY_HOSTS"))
		if e != nil {
			return e
		}
		http.DefaultTransport = transport
	}
	initCtx, stop := context.WithTimeout(ctx, 35*time.Second)
	store, e := mysql.Open(initCtx, dsn)
	stop()
	if e != nil {
		return e
	}
	defer store.Close()
	if *migrateOnly {
		return nil
	}
	user, pw := os.Getenv("AGENT_ADMIN_USER"), os.Getenv("AGENT_ADMIN_PASSWORD")
	if user == "" || len(pw) < 12 {
		return fmt.Errorf("configure AGENT_ADMIN_USER and an AGENT_ADMIN_PASSWORD of at least 12 bytes")
	}
	secrets, e := application.NewSecrets(store, os.Getenv("AGENT_MASTER_KEY"))
	if e != nil {
		return e
	}
	if e := paths.prepareDirectories(); e != nil {
		return e
	}
	if *demo {
		if e = seedDemo(ctx, store, filepath.Join(filepath.Dir(paths.data), "demo-api-key")); e != nil {
			return e
		}
	}
	localexec := localexec.New(paths.data, paths.cli)
	mcpExec := mcp.New(paths.data)
	defer mcpExec.Close()
	provider := models{model.New()}
	bus := &runtime.Bus{}
	concurrency, e := strconv.Atoi(env("AGENT_WORKERS", "4"))
	if e != nil || concurrency < 1 || concurrency > 64 {
		return fmt.Errorf("AGENT_WORKERS must be between 1 and 64")
	}
	stopFeishuOnUnknown, e := strconv.ParseBool(env("AGENT_FEISHU_STOP_ON_UNKNOWN_TOOL", "false"))
	if e != nil {
		return fmt.Errorf("AGENT_FEISHU_STOP_ON_UNKNOWN_TOOL must be a boolean")
	}
	fs := feishu.New(store, secrets, localexec)
	schedules := &application.ScheduleService{Repository: store}
	users := &application.UserService{Repository: store}
	fs.SetUserService(users)
	accounts := &application.PersonalCLIAccounts{
		Catalog: store, Secrets: secrets, Users: users,
		Credentials: application.EncryptedCLICredentials{Repository: store, Secrets: secrets},
		Drivers: map[string]application.PersonalCLIDriver{
			"platform:lark-cli": feishu.PersonalCLI{Manager: fs, Scopes: os.Getenv("AGENT_FEISHU_CLI_SCOPES")},
			"platform:gh":       githubcli.Personal{ClientID: os.Getenv("AGENT_GITHUB_CLI_CLIENT_ID")},
		},
	}
	worker := &runtime.Worker{
		Store: store, Model: provider, Local: localexec, MCP: mcpExec,
		Secrets: secrets, Accounts: accounts, ScheduleTools: fs.ScheduleTools(schedules), Users: users,
		CLIAuthRequired: func(run domain.Run, tool domain.ToolDefinition) string {
			return fs.CLIAuthRequired(ctx, accounts, run, tool)
		},
		Files: localexec, Bus: bus, Workers: concurrency, StopFeishuOnUnknownTool: stopFeishuOnUnknown,
	}
	workers := worker.Start(ctx)
	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		application.RunScheduler(ctx, store, func(err error) { slog.Warn("schedule dispatch", "error", err) })
	}()
	fs.Start(ctx)
	address := env("AGENT_LISTEN", "127.0.0.1:18080")
	hlog.SetLevel(hlog.LevelWarn)
	h := server.New(server.WithHostPorts(address), server.WithSenseClientDisconnection(true), server.WithMaxRequestBodySize(12<<20), server.WithExitWaitTime(5*time.Second))
	api := &httpapi.API{Store: store, Files: localexec, Secrets: secrets, Model: provider, MCP: mcpExec, Feishu: fs, Schedules: schedules,
		Bus: bus, Ready: store.PingContext, WebRoot: paths.web, Users: users, CLIAccounts: accounts}
	api.Register(h, user, pw, env("AGENT_SECURE_COOKIE", "false") == "true")
	errc := make(chan error, 1)
	go func() { errc <- h.Run() }()
	slog.Info("cclow listening", "address", address, "demo", *demo)
	select {
	case e = <-errc:
		cancel()
	case <-ctx.Done():
		shutdown, done := context.WithTimeout(context.Background(), 6*time.Second)
		_ = h.Shutdown(shutdown)
		done()
	}
	drain, stopDrain := context.WithTimeout(context.Background(), 6*time.Second)
	defer stopDrain()
	select {
	case <-workers:
	case <-drain.Done():
	}
	select {
	case <-schedulerDone:
	case <-drain.Done():
	}
	select {
	case <-fs.Done():
	case <-drain.Done():
	}
	return e
}
func seedDemo(ctx context.Context, s application.Catalog, keyFile string) error {
	pack := func(v any) json.RawMessage { p, _ := json.Marshal(v); return p }
	for _, r := range []domain.Resource{
		{Kind: "tenant", ID: "demo", Name: "演示项目", Enabled: true, Data: pack(map[string]any{"description": "本地演示；模型为确定性测试适配器"})},
		{Tenant: "demo", Kind: "model", ID: "demo-model", Name: "本地演示模型", Enabled: true, Data: pack(domain.ModelConfig{Provider: "demo", Protocol: "demo", Model: "deterministic-demo", ContextWindow: 32768})},
		{Tenant: "demo", Kind: "agent", ID: "assistant", Name: "演示助手", Enabled: true, Data: pack(domain.Agent{Prompt: "你是本地演示助手。", Model: domain.Ref{Scope: "project", ID: "demo-model"}})},
	} {
		existing, e := s.GetResource(ctx, r.Tenant, r.Kind, r.ID, 0)
		if e == nil {
			if r.Kind == "tenant" && !existing.Enabled {
				return nil
			}
			continue
		}
		if !errors.Is(e, domain.ErrNotFound) {
			return e
		}
		// A deleted sample resource still has a historical revision.
		if _, e = s.GetResource(ctx, r.Tenant, r.Kind, r.ID, 1); e == nil {
			continue
		}
		if !errors.Is(e, domain.ErrNotFound) {
			return e
		}
		if _, e = s.PutResource(ctx, r, 0); e != nil {
			return e
		}
	}
	record, e := os.ReadFile(keyFile)
	if e == nil {
		if principal, authErr := s.Authenticate(ctx, strings.TrimSpace(string(record))); authErr == nil && principal.Tenant == "demo" && principal.App == "demo-app" {
			return nil
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	key, e := s.NewKey(ctx, "demo", "demo-app")
	if e != nil {
		return e
	}
	temp, e := os.CreateTemp(filepath.Dir(keyFile), ".demo-key-")
	if e != nil {
		return e
	}
	defer os.Remove(temp.Name())
	if _, e = temp.WriteString(key + "\n"); e != nil {
		_ = temp.Close()
		return e
	}
	if e = temp.Close(); e != nil {
		return e
	}
	return os.Rename(temp.Name(), keyFile)
}
