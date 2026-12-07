package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartupChecksConsoleAtEnvFileLocation(t *testing.T) {
	deployment := t.TempDir()
	envFile := filepath.Join(deployment, "cclow.env")
	if err := os.WriteFile(envFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("AGENT_DEPLOY_ROOT", "")
	t.Setenv("AGENT_WEB_ROOT", "console")
	t.Setenv("AGENT_MYSQL_DSN", "invalid-fixture-dsn")
	commandLine, args := flag.CommandLine, os.Args
	t.Cleanup(func() { flag.CommandLine, os.Args = commandLine, args })
	flag.CommandLine = flag.NewFlagSet("cclow", flag.ContinueOnError)
	os.Args = []string{"cclow", "--env", envFile}

	err := run()
	want := filepath.Join(deployment, "console", "index.html")
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected missing console error referring to %s, got %v", want, err)
	}
}

func TestDeploymentPathsStayAnchoredOutsideWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	for _, setting := range []string{"AGENT_DEPLOY_ROOT", "AGENT_DATA_DIR", "AGENT_CLI_ROOT", "AGENT_WEB_ROOT"} {
		t.Setenv(setting, "")
	}
	if _, err := resolveDeployment(""); err == nil {
		t.Fatal("env-only startup accepted CWD-relative defaults")
	}
	want := deploymentPaths{
		data: filepath.Join(root, ".local", "data"),
		cli:  filepath.Join(root, ".local", "cli"),
		web:  filepath.Join(root, "web", "dist"),
	}
	if got, err := resolveDeployment(filepath.Join(root, ".env")); err != nil || got != want {
		t.Fatalf("resolved from environment file as %+v, want %+v (error %v)", got, want, err)
	}
	t.Setenv("AGENT_DEPLOY_ROOT", root)
	t.Setenv("AGENT_WEB_ROOT", "console")
	want.web = filepath.Join(root, "console")
	if got, err := resolveDeployment(""); err != nil || got != want {
		t.Fatalf("resolved from deployment root as %+v, want %+v (error %v)", got, want, err)
	}
}

func TestLocalSetupUsesConfiguredPortForBothDatabases(t *testing.T) {
	root, command := localSetupFixture(t)
	command.Env = append(command.Environ(), "AGENT_DB_PORT=13316")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("setup failed: %v: %s", err, output)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{
		"AGENT_DB_PORT=13316",
		"@tcp(127.0.0.1:13316)/agentcore?",
		"@tcp(127.0.0.1:13316)/agentcore_test?",
	} {
		if !strings.Contains(string(raw), field) {
			t.Errorf("generated configuration missed %q", field)
		}
	}
}

func TestLocalSetupNeverDerivesTestDSNFromServiceDSN(t *testing.T) {
	root, command := localSetupFixture(t)
	envFile := filepath.Join(root, ".env")
	original := "AGENT_MYSQL_DSN=fixture@tcp(localhost:3306)/business\n"
	if err := os.WriteFile(envFile, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	output, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "AGENT_MYSQL_TEST_DSN") {
		t.Errorf("expected local setup to finish with separate test configuration instructions, got %v: %s", err, output)
	}
	got, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Error("setup changed the serving environment")
	}
}

func localSetupFixture(t *testing.T) (string, *exec.Cmd) {
	t.Helper()
	root := t.TempDir()
	scripts := filepath.Join(root, "scripts")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{scripts, bin} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Stub Docker and npm so these tests exercise the setup script without
	// touching a real database, dependency installation or console build.
	for name, contents := range map[string]string{
		"docker":  "#!/bin/sh\nexit 0\n",
		"npm":     "#!/bin/sh\nexit 0\n",
		"openssl": "#!/bin/sh\nprintf '%s\\n' 0123456789abcdef\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(contents), 0700); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile("../../scripts/setup-local.sh")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(scripts, "setup-local.sh")
	if err := os.WriteFile(path, script, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", path)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "AGENT_MYSQL_DSN=", "AGENT_MYSQL_TEST_DSN=")
	return root, cmd
}
