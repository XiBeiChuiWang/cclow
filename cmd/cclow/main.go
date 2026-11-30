package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/agent"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/auth"
	"github.com/XiBeiChuiWang/cclow/internal/channel"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/XiBeiChuiWang/cclow/internal/httpapi"
	"github.com/XiBeiChuiWang/cclow/internal/mcpclient"
	"github.com/XiBeiChuiWang/cclow/internal/model"
	"github.com/XiBeiChuiWang/cclow/internal/processtool"
	"github.com/XiBeiChuiWang/cclow/internal/retrieval"
	"github.com/XiBeiChuiWang/cclow/internal/scheduler"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	toolrouter "github.com/XiBeiChuiWang/cclow/internal/tools"
	"github.com/cloudwego/hertz/pkg/app/server"
	hzconfig "github.com/cloudwego/hertz/pkg/common/config"
)

func main() {
	path := flag.String("config", "config.local.json", "JSON configuration file")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if e := run(ctx, *path, nil); e != nil {
		slog.Error("service stopped", "error", e.Error())
		os.Exit(1)
	}
}
func run(ctx context.Context, path string, listener net.Listener) error {
	cfg, e := config.Load(path)
	if e != nil {
		return e
	}
	if e = cfg.PrepareSkills(); e != nil {
		return fmt.Errorf("Skill snapshot preparation failed: %w", e)
	}
	resolver, e := auth.New(cfg.AccessKeys)
	if e != nil {
		return e
	}
	dsn, e := cfg.DSN()
	if e != nil {
		return e
	}
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	store, e := storemysql.Open(startup, dsn)
	if e != nil {
		return fmt.Errorf("database connection failed")
	}
	defer store.Close()
	if e = store.Migrate(startup); e != nil {
		return fmt.Errorf("database migration failed")
	}
	for _, credential := range resolver.BootstrapCredentials() {
		if e = store.EnsureCredential(startup, credential); e != nil {
			return fmt.Errorf("credential bootstrap failed")
		}
	}
	resolver.UseRepository(store)
	adminRef, e := cfg.AdminKeyReference()
	if e != nil {
		return e
	}
	if adminRef != "" {
		if e = resolver.SetAdminKey(os.Getenv(adminRef)); e != nil {
			return e
		}
	}
	store.SetRuntimeLimits(cfg.Limits)
	manager, e := control.New(startup, store, cfg)
	if e != nil {
		return fmt.Errorf("management setup failed: %w", e)
	}
	stopCLIInventory := manager.StartCLIInventory(ctx)
	defer stopCLIInventory()
	cfg.Source = manager.Source
	live, e := manager.Snapshot(startup)
	if e != nil {
		return fmt.Errorf("managed configuration setup failed: %w", e)
	}
	files, err := artifact.NewLocal(cfg.Environment.DataRoot)
	if err != nil {
		return fmt.Errorf("artifact storage setup failed")
	}
	tools, err := environment.NewExecutor(environment.Options{Secrets: manager.Secrets, CLIAuthResolver: manager, Artifacts: files, DataRoot: cfg.Environment.DataRoot, Socket: cfg.Environment.DockerSocket}, cfg.Environment.EnabledDrivers)
	if err != nil {
		return fmt.Errorf("execution storage setup failed: %w", err)
	}
	needsDocker := false
	for _, tenant := range live.Tenants {
		if tenant.Enabled != nil && !*tenant.Enabled {
			continue
		}
		if tenant.Execution != nil && core.ExecutionDriver(tenant.Execution) == "docker" {
			needsDocker = true
		}
		for _, profile := range tenant.Environments {
			if core.ExecutionDriver(&profile.ExecutionConfig) == "docker" {
				needsDocker = true
			}
		}
		for _, server := range tenant.MCPServers {
			if server.Execution != nil && core.ExecutionDriver(server.Execution) == "docker" {
				needsDocker = true
			}
		}
	}
	if needsDocker {
		docker, err := environment.NewDocker(environment.Options{DataRoot: cfg.Environment.DataRoot, Socket: cfg.Environment.DockerSocket})
		if err != nil {
			return err
		}
		if err = docker.Ping(startup); err != nil {
			return fmt.Errorf("Docker execution environment is not ready: %w", err)
		}
	}

	registry, err := skills.NewRegistry(cfg.Environment.DataRoot)
	if err != nil {
		return fmt.Errorf("Skill registry setup failed")
	}
	mcpManager, err := mcpclient.New(ctx, mcpclient.Options{EnabledDrivers: cfg.Environment.EnabledDrivers, Secrets: manager.Secrets, DataRoot: cfg.Environment.DataRoot, DockerSocket: cfg.Environment.DockerSocket})
	if err != nil {
		return err
	}
	defer mcpManager.Close()
	manager.OnStop = func(tenant string) { mcpManager.Refresh(tenant, "") }
	router := toolrouter.New(tools, processtool.New(tools), registry, mcpManager, retrieval.NewTools(retrieval.NewHTTP(nil).WithSecrets(manager.Secrets)))
	for _, tenant := range live.Tenants {
		if tenant.Enabled != nil && !*tenant.Enabled {
			continue
		}
		for _, binding := range tenant.Bindings {
			if binding.Disabled {
				continue
			}
			for _, id := range append([]string{binding.AgentID}, binding.AllowedAgentIDs...) {
				resolved, err := live.Resolve(tenant.ID, binding.ID, id)
				if err != nil {
					return err
				}
				if err = router.Validate(resolved); err != nil {
					return err
				}
			}
		}
	}
	runtime := agent.New(store, model.New(nil).WithSecrets(manager.Secrets), agent.Options{Guard: manager.Guard, Tools: router, MaxActive: cfg.MaxActive, PollInterval: time.Duration(cfg.PollMillis) * time.Millisecond})
	// Install shared configuration hooks before any background worker reads cfg.
	var opts []hzconfig.Option
	if listener != nil {
		opts = append(opts, server.WithListener(listener))
	}
	h := httpapi.NewManaged(store, runtime, resolver, cfg, files, manager, opts...)
	runtime.Start(ctx)
	schedules := scheduler.New(store, func(ctx context.Context, v core.Schedule) (core.AgentConfig, error) {
		return cfg.Resolve(v.TenantID, v.BindingID, v.AgentID)
	}, scheduler.Options{Wake: runtime.Wake})
	schedules.Start(ctx)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = schedules.Close(closeCtx)
	}()
	deliverySender := delivery.NewSender(nil).WithSecrets(manager.Secrets)
	deliveryOptions := delivery.Options{Policy: func(ctx context.Context, v core.DeliveryClaim) (bool, error) {
		live, e := manager.Snapshot(ctx)
		if e != nil {
			return false, e
		}
		return live.DeliveryEnabled(v.TenantID, v.BindingID, v.TargetKind, v.EndpointID), nil
	}}
	deliveries := delivery.NewWorker(store, deliverySender, deliveryOptions)
	feedback := delivery.NewFeishuFeedbackWorker(store, deliverySender, deliveryOptions)
	feedback.Start(ctx)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = feedback.Close(closeCtx)
	}()
	deliveries.Start(ctx)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = deliveries.Close(closeCtx)
	}()
	checkRunner, e := control.NewCheckRunner(ctx, manager)
	if e != nil {
		return fmt.Errorf("check worker setup failed")
	}
	defer checkRunner.Close()
	checks := control.NewCheckWorker(store, checkRunner, control.CheckWorkerOptions{})
	checks.Start(ctx)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		checks.Close(closeCtx)
	}()
	management := control.NewManagementWorker(manager)
	management.Handle("skill_import", manager.RunSkillImport)
	manager.RegisterCLIAuthHandlers(management)
	management.Start(ctx)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = management.Close(closeCtx)
	}()

	connections := channel.NewFeishuConnections(store, cfg, manager.Secrets, channel.FeishuConnectionOptions{})
	connections.Start(ctx)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = connections.Close(closeCtx)
	}()

	done := make(chan error, 1)
	go func() { done <- h.Run() }()
	select {
	case e = <-done:
	case <-ctx.Done():
	}
	shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	// Stop computation and close subscriptions before draining HTTP streams. Durable runs remain recoverable.
	connectionErr := connections.Close(shutdown)
	managementErr := management.Close(shutdown)
	checkErr := checks.Close(shutdown)
	scheduleErr := schedules.Close(shutdown)
	runtimeErr := runtime.Close(shutdown)
	feedbackErr := feedback.Close(shutdown)
	deliveryErr := deliveries.Close(shutdown)
	httpErr := h.Shutdown(shutdown)
	_ = h.Engine.Close()
	if e != nil {
		return fmt.Errorf("HTTP listener stopped: %w", e)
	}
	if connectionErr != nil {
		return fmt.Errorf("Feishu connection shutdown timed out")
	}
	if managementErr != nil {
		return fmt.Errorf("management worker shutdown timed out")
	}
	if checkErr != nil {
		return fmt.Errorf("check worker shutdown timed out")
	}
	if scheduleErr != nil {
		return fmt.Errorf("schedule shutdown timed out")
	}
	if feedbackErr != nil {
		return fmt.Errorf("Feishu feedback shutdown timed out")
	}
	if deliveryErr != nil {
		return fmt.Errorf("delivery shutdown timed out")
	}
	if runtimeErr != nil {
		return fmt.Errorf("runtime shutdown timed out")
	}
	if httpErr != nil && ctx.Err() == nil {
		return fmt.Errorf("HTTP shutdown failed")
	}
	return nil
}
