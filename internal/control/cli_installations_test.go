package control_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"os"
	"testing"
)

func TestCLIInstallationPublishesVerifiedExecutableAndPreservesOldBinding(t *testing.T) {
	ctx := context.Background()
	s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	cfg := &config.Config{Database: config.Database{DSNEnv: "DB"}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}, Environment: config.Environment{DataRoot: t.TempDir(), EnabledDrivers: []string{"local"}}, Tenants: []config.Tenant{{ID: "a", Environments: []config.EnvironmentProfile{{ID: "local", ExecutionConfig: core.ExecutionConfig{Driver: "local"}}}}}}
	m, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "admin"}
	w := control.NewManagementWorker(m)
	defer w.Close(ctx)
	req := control.CLIInstallationRequest{ID: "tool", EnvironmentID: "local", Kind: "command", Executable: "bin/tool", InstallCommand: []string{"/bin/sh", "-c", `mkdir -p bin; printf '#!/bin/sh\nprintf "tool 1.0\\n"\n' > bin/tool; chmod +x bin/tool`}}
	job, _, e := m.CreateCLIInstallation(ctx, p, req, "install-one")
	if e != nil {
		t.Fatal(e)
	}
	if worked, e := w.Once(ctx); e != nil || !worked {
		t.Fatal(worked, e)
	}
	completed, e := s.GetManagementJob(ctx, "a", job.ID)
	if e != nil || completed.Status != "succeeded" {
		t.Fatal(completed, e)
	}
	binding, e := m.Get(ctx, "a", "cli-bindings", "tool")
	if e != nil {
		t.Fatal(e)
	}
	var cli config.CLIBinding
	if e = json.Unmarshal(binding.Body, &cli); e != nil {
		t.Fatal(e)
	}
	if cli.InstallationID != job.ID {
		t.Fatal(cli)
	}
	if _, e = os.Stat(cli.Command[0]); e != nil {
		t.Fatal(e)
	}
	// Replay must work even though publication created a binding/version.
	again, dup, e := m.CreateCLIInstallation(ctx, p, req, "install-one")
	if e != nil || !dup || again.ID != job.ID {
		t.Fatal(again, dup, e)
	}
	req.ExpectedVersion = binding.Version
	req.InstallCommand = []string{"/bin/sh", "-c", "exit 17"}
	failed, _, e := m.CreateCLIInstallation(ctx, p, req, "failed-upgrade")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.Once(ctx); e != nil {
		t.Fatal(e)
	}
	failed, e = s.GetManagementJob(ctx, "a", failed.ID)
	if e != nil || failed.Status != "failed" {
		t.Fatal(failed, e)
	}
	unchanged, e := m.Get(ctx, "a", "cli-bindings", "tool")
	if e != nil || unchanged.Version != binding.Version || string(unchanged.Body) != string(binding.Body) {
		t.Fatal(unchanged, e)
	}

	req.InstallCommand = []string{"/bin/sh", "-c", `mkdir -p bin; printf '#!/bin/sh\nprintf "tool 2.0\\n"\n' > bin/tool; chmod +x bin/tool`}
	stale, _, e := m.CreateCLIInstallation(ctx, p, req, "stale-upgrade")
	if e != nil {
		t.Fatal(e)
	}
	newer, _, e := m.Mutate(ctx, p, "cli-bindings", "tool", binding.Body, binding.Version, false, "concurrent-binding-change", nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.Once(ctx); e != nil {
		t.Fatal(e)
	}
	stale, e = s.GetManagementJob(ctx, "a", stale.ID)
	if e != nil || stale.Status != "failed" || stale.Error == nil {
		t.Fatal(stale, e)
	}
	current, e := m.Get(ctx, "a", "cli-bindings", "tool")
	if e != nil || current.Version != newer.Version {
		t.Fatal(current, e)
	}
	var after config.CLIBinding
	if e = json.Unmarshal(current.Body, &after); e != nil || after.InstallationID != cli.InstallationID || after.Command[0] != cli.Command[0] {
		t.Fatal(after, e)
	}
}
