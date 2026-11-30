package control_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"os"
	"path/filepath"
	"testing"
)

func TestManualCLIInventoryJobAndDependencyGuard(t *testing.T) {
	s, e := storemysql.Open(t.Context(), testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Migrate(t.Context()); e != nil {
		t.Fatal(e)
	}
	t.Setenv("CLI_TEST_ADMIN", "test-admin")
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "bin"), 0700)
	os.WriteFile(filepath.Join(root, "bin", "tool"), []byte("#!/bin/sh\necho 'tool 1.2.3'\n"), 0700)
	cfg := &config.Config{AdminKeyEnv: "CLI_TEST_ADMIN", Database: config.Database{DSNEnv: "DB"}, Environment: config.Environment{DataRoot: t.TempDir(), EnabledDrivers: []string{"local"}}, Tenants: []config.Tenant{{ID: "a", Environments: []config.EnvironmentProfile{{ID: "local", ExecutionConfig: core.ExecutionConfig{Driver: "local", CLIRoot: root}}}}}}
	m, e := control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	inv, e := m.CLIInventory(t.Context(), p, "local")
	if e != nil || inv.Status != "unchecked" {
		t.Fatal(inv, e)
	}
	job, replay, e := m.CreateCLICheck(t.Context(), p, "local", "check")
	if e != nil || replay {
		t.Fatal(job, e)
	}
	again, replay, e := m.CreateCLICheck(t.Context(), p, "local", "check")
	if e != nil || !replay || again.ID != job.ID {
		t.Fatal("lost command identity", again, replay, e)
	}
	w := control.NewManagementWorker(m)
	defer w.Close(t.Context())
	if worked, e := w.Once(t.Context()); e != nil || !worked {
		t.Fatal(worked, e)
	}
	inv, e = m.CLIInventory(t.Context(), p, "local")
	if e != nil || len(inv.Items) != 1 || inv.Items[0].Version != "1.2.3" {
		t.Fatal(inv, e)
	}
	runConfig := core.AgentConfig{TenantID: "a", BindingID: "_debug", Execution: &core.ExecutionConfig{Driver: "local", CLIRoot: root}, CLICommands: []core.CLICommand{{ID: "tool", Command: []string{filepath.Join(root, "bin", "tool")}, Constraints: []string{"^2.0.0"}}}}
	if e = m.Guard(t.Context(), runConfig); core.AsError(e).Code != "CLI_VERSION_MISMATCH" {
		t.Fatal("guard did not reject before inference", e)
	}
}

func TestSkillDeclaredDependenciesAreVisibleBeforeAndAfterSoftwareCheck(t *testing.T) {
	m, s, _ := skillImportManager(t)
	cfg, e := m.Snapshot(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	cfg.Environment.EnabledDrivers = []string{"local"}
	m, e = control.New(t.Context(), s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "bin"), 0700)
	os.WriteFile(filepath.Join(root, "bin", "tool"), []byte("#!/bin/sh\necho 'tool 1.2.3'\n"), 0700)
	raw, _ := json.Marshal(map[string]any{"id": "local", "driver": "local", "cli_root": root})
	if _, _, e := m.Mutate(t.Context(), p, "environments", "local", raw, 0, false, "env", nil); e != nil {
		t.Fatal(e)
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range map[string]string{"SKILL.md": string(importMarkdown("use the tool")), "cclow.yaml": "schema_version: 1\nrequires:\n  cli:\n    - name: tool\n      version: ^2.0.0\n"} {
		f, _ := z.Create(name)
		f.Write([]byte(body))
	}
	z.Close()
	job, _, e := m.CreateSkillUploadImport(t.Context(), p, "skill.zip", b.Bytes(), "upload-cli")
	if e != nil {
		t.Fatal(e)
	}
	job = runSkillImport(t, m, s, job)
	preview, _ := json.Marshal(job.Result)
	if !bytes.Contains(preview, []byte(`"requires"`)) {
		t.Fatal("manifest missing in import preview", string(preview))
	}
	if _, _, e = m.ApplySkillImport(t.Context(), p, job.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "apply-cli"); e != nil {
		t.Fatal(e)
	}
	result, e := m.SkillDependencies(t.Context(), p, "example", "")
	if e != nil {
		t.Fatal(e)
	}
	if result["items"].([]control.SkillCLIDependency)[0].Status != "environment_required" {
		t.Fatal(result)
	}
	check, _, e := m.CreateCLICheck(t.Context(), p, "local", "inspect-cli")
	if e != nil {
		t.Fatal(e)
	}
	_ = check
	worker := control.NewManagementWorker(m)
	defer worker.Close(t.Context())
	if worked, e := worker.Once(t.Context()); e != nil || !worked {
		t.Fatal(worked, e)
	}
	result, e = m.SkillDependencies(t.Context(), p, "example", "local")
	if e != nil {
		t.Fatal(e)
	}
	item := result["items"].([]control.SkillCLIDependency)[0]
	if item.Status != "version_mismatch" || item.ActualVersion != "1.2.3" || item.AuthorizationConfigured || item.BindingID != "" {
		t.Fatal(item)
	}
	p.TenantID = "b"
	if _, e = m.SkillDependencies(t.Context(), p, "example", "local"); core.AsError(e).HTTPStatus != 404 {
		t.Fatal("foreign dependencies exposed", e)
	}
}
