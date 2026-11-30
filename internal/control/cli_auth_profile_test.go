package control_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIAuthProfileOwnHomeAndEphemeralInput(t *testing.T) {
	m, p := authManager(t)
	ctx := context.Background()
	script := filepath.Join(t.TempDir(), "auth")
	if e := os.WriteFile(script, []byte("#!/bin/sh\ncase \"$1\" in\nlogin) printf '%s' \"$HOME\" > \"$HOME/account\"; echo 'Open https://example.test/login code ABC';;\nstatus) test -s \"$HOME/account\";;\nlogout) rm -f \"$HOME/account\";;\nesac\n"), 0700); e != nil {
		t.Fatal(e)
	}
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "profile", Kind: "cli_profile", LoginCommand: []string{script, "login"}, StatusCommand: []string{script, "status"}, LogoutCommand: []string{script, "logout"}})
	if e != nil {
		t.Fatal(e)
	}
	w := control.NewManagementWorker(m)
	m.RegisterCLIAuthHandlers(w)
	homes := []string{}
	for _, user := range []string{"one", "two"} {
		c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "profile", Mode: "user", UserID: user})
		if e != nil {
			t.Fatal(e)
		}
		job, _, e := m.CreateCLIAuthJob(ctx, p, c.ID, "login", core.NewID("key"))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Once(ctx); e != nil {
			t.Fatal(e)
		}
		got, e := m.Store.GetManagementJob(ctx, "a", job.ID)
		if e != nil || got.Status != "succeeded" || !strings.Contains(got.Logs, "ABC") {
			t.Fatal(got, e)
		}
		r := authRun(t, m, user, "")
		material, e := m.ResolveCLIAuth(ctx, "a", r.ID, core.CLIAuthBinding{ProviderID: "profile", Mode: "user"})
		if e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile(filepath.Join(material.Profile, "account"))
		if e != nil || string(raw) != material.Profile {
			t.Fatal("HOME not scoped", e)
		}
		homes = append(homes, material.Profile)
		if e = m.CLIAuthInput(ctx, p, c.ID, "never persist"); e == nil {
			t.Fatal("input accepted without active job")
		}
	}
	if homes[0] == homes[1] {
		t.Fatal("accounts share HOME")
	}
}
func TestCLIAuthInputIsEphemeralAndNeverEchoed(t *testing.T) {
	m, p := authManager(t)
	ctx := context.Background()
	script := filepath.Join(t.TempDir(), "interactive")
	if e := os.WriteFile(script, []byte("#!/bin/sh\ncase \"$1\" in\nlogin) echo 'Enter code'; read secret; echo \"$secret\"; printf '%s' \"$secret\" > \"$HOME/token\";;\nstatus) test -s \"$HOME/token\";;\nlogout) rm -f \"$HOME/token\";;\nesac\n"), 0700); e != nil {
		t.Fatal(e)
	}
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "interactive", Kind: "cli_profile", LoginCommand: []string{script, "login"}, StatusCommand: []string{script, "status"}, LogoutCommand: []string{script, "logout"}})
	if e != nil {
		t.Fatal(e)
	}
	c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "interactive", Mode: "project"})
	if e != nil {
		t.Fatal(e)
	}
	job, _, e := m.CreateCLIAuthJob(ctx, p, c.ID, "login", "login")
	if e != nil {
		t.Fatal(e)
	}
	w := control.NewManagementWorker(m)
	m.RegisterCLIAuthHandlers(w)
	done := make(chan error, 1)
	go func() { _, e := w.Once(ctx); done <- e }()
	until := time.Now().Add(3 * time.Second)
	for {
		e = m.CLIAuthInput(ctx, p, c.ID, "fixture-login-password")
		if e == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal(e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	got, e := m.Store.GetManagementJob(ctx, "a", job.ID)
	if e != nil || got.Status != "succeeded" {
		t.Fatal(got, e)
	}
	if strings.Contains(got.Logs, "fixture-login-password") || strings.Contains(string(got.Request), "fixture-login-password") {
		t.Fatal("ephemeral input leaked")
	}
}

func TestCLIAuthAutomatedLoginNeverPersistsProfileCredentials(t *testing.T) {
	m, p := authManager(t)
	ctx := t.Context()
	script := filepath.Join(t.TempDir(), "automated")
	body := `#!/bin/sh
case "$1" in
login) echo 'Open https://example.test/login code SAFE'; echo 'automated-private-token'; sleep 0.1; printf '%s' '{"access_token":"automated-private-token","refresh_token":"automated-private-refresh"}' > "$HOME/credentials.json"; cat "$HOME/credentials.json"; echo; echo 'automated-private-token';;
status) test -s "$HOME/credentials.json";;
logout) rm -f "$HOME/credentials.json";;
esac
`
	if e := os.WriteFile(script, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "automated", Kind: "cli_profile", LoginCommand: []string{script, "login"}, StatusCommand: []string{script, "status"}, LogoutCommand: []string{script, "logout"}})
	if e != nil {
		t.Fatal(e)
	}
	c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "automated", Mode: "project"})
	if e != nil {
		t.Fatal(e)
	}
	job, _, e := m.CreateCLIAuthJob(ctx, p, c.ID, "login", "automated-login")
	if e != nil {
		t.Fatal(e)
	}
	w := control.NewManagementWorker(m)
	m.RegisterCLIAuthHandlers(w)
	if _, e = w.Once(ctx); e != nil {
		t.Fatal(e)
	}
	got, e := m.Store.GetManagementJob(ctx, "a", job.ID)
	if e != nil || got.Status != "succeeded" {
		t.Fatal(got, e)
	}
	raw, e := json.Marshal(got)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(raw), "automated-private-") {
		t.Fatal("profile credentials leaked into persisted management job / API representation")
	}
	if !strings.Contains(got.Logs, "https://example.test/login") {
		t.Fatal("safe login instructions missing")
	}
}

func TestCLIAuthRealDockerNonrootProfileLoginAndRuntime(t *testing.T) {
	image, socket := os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE"), os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if image == "" || socket == "" {
		t.Skip("requires pinned Docker image and socket")
	}
	if os.Geteuid() == 0 {
		t.Skip("regression requires non-root Core")
	}
	m, p := authManager(t)
	ctx := t.Context()
	cfg, e := m.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	cfg.Environment.EnabledDrivers = []string{"docker"}
	cfg.Environment.DockerSocket = socket
	x := core.ExecutionConfig{Driver: "docker", Image: image, UID: 1000, GID: 1000, MemoryMiB: 128, CPUMillis: 500, PIDs: 32, TimeoutSeconds: 10, Network: "none"}
	cfg.Tenants[0].Execution = &x
	m, e = control.New(ctx, m.Store, cfg)
	if e != nil {
		t.Fatal(e)
	}
	_, e = m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "docker-profile", Kind: "cli_profile", LoginCommand: []string{"/bin/sh", "-c", `umask 077; printf '%s' '{"access_token":"docker-private-token"}' > "$HOME/credentials.json"`}, StatusCommand: []string{"/bin/sh", "-c", `test -s "$HOME/credentials.json"`}, LogoutCommand: []string{"/bin/sh", "-c", `rm -f "$HOME/credentials.json"`}})
	if e != nil {
		t.Fatal(e)
	}
	c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "docker-profile", Mode: "user", UserID: "one"})
	if e != nil {
		t.Fatal(e)
	}
	job, _, e := m.CreateCLIAuthJob(ctx, p, c.ID, "login", "docker-login")
	if e != nil {
		t.Fatal(e)
	}
	w := control.NewManagementWorker(m)
	m.RegisterCLIAuthHandlers(w)
	if _, e = w.Once(ctx); e != nil {
		t.Fatal(e)
	}
	got, e := m.Store.GetManagementJob(ctx, "a", job.ID)
	if e != nil || got.Status != "succeeded" {
		t.Fatalf("Docker profile login: %+v %v", got, e)
	}
	r := authRun(t, m, "one", "")
	binding := core.CLIAuthBinding{ProviderID: "docker-profile", Mode: "user"}
	material, e := m.ResolveCLIAuth(ctx, "a", r.ID, binding)
	if e != nil {
		t.Fatal(e)
	}
	info, e := os.Stat(filepath.Join(material.Profile, "credentials.json"))
	if e != nil {
		t.Fatal(e)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatal("profile permissions were broadened", info.Mode())
	}
	runtime, e := environment.NewDocker(environment.Options{DataRoot: cfg.Environment.DataRoot, Socket: socket, CLIAuthResolver: m})
	if e != nil {
		t.Fatal(e)
	}
	x.CLIAuth = []core.CLIAuthBinding{binding}
	agent := core.AgentConfig{TenantID: "a", Execution: &x}
	v := core.ToolInvocation{ID: core.NewID("inv"), TenantID: "a", RunID: r.ID, ConversationID: core.NewID("conv"), ToolCall: core.ToolCall{ID: "call", Name: "shell", Arguments: `{"command":"cat \"$HOME/credentials.json\"; printf runtime > \"$HOME/runtime-marker\""}`}}
	defer runtime.RemoveTask(context.Background(), v, agent)
	if e = runtime.Prepare(ctx, v, agent); e != nil {
		t.Fatal(e)
	}
	result, e := runtime.Execute(ctx, v, agent)
	if e != nil || result.ExitCode != 0 || !strings.Contains(result.Stdout, "[REDACTED]") || strings.Contains(result.Stdout, "docker-private-token") {
		t.Fatalf("runtime profile unreadable or leaked: %+v %v", result, e)
	}
	raw, e := os.ReadFile(filepath.Join(material.Profile, "runtime-marker"))
	if e != nil || string(raw) != "runtime" {
		t.Fatal("runtime cannot write same private profile", e)
	}
}

func TestCLIAuthCanceledLoginKillsDescendants(t *testing.T) {
	m, p := authManager(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	script := filepath.Join(dir, "cancel-login")
	ready := filepath.Join(dir, "ready")
	body := fmt.Sprintf("#!/bin/sh\n(sleep 1; echo unauthorized > \"$HOME/token\") &\nprintf '%%s' \"$HOME\" > %q\nwait\n", ready)
	if e := os.WriteFile(script, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "cancel-login", Kind: "cli_profile", LoginCommand: []string{script}, StatusCommand: []string{"/bin/true"}, LogoutCommand: []string{"/bin/true"}})
	if e != nil {
		t.Fatal(e)
	}
	c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "cancel-login", Mode: "project"})
	if e != nil {
		t.Fatal(e)
	}
	_, _, e = m.CreateCLIAuthJob(ctx, p, c.ID, "login", "cancel-login")
	if e != nil {
		t.Fatal(e)
	}
	w := control.NewManagementWorker(m)
	m.RegisterCLIAuthHandlers(w)
	done := make(chan struct{})
	go func() { defer close(done); _, _ = w.Once(ctx) }()
	var home []byte
	deadline := time.Now().Add(3 * time.Second)
	for len(home) == 0 {
		home, _ = os.ReadFile(ready)
		if time.Now().After(deadline) {
			t.Fatal("login did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	time.Sleep(1200 * time.Millisecond)
	if _, e = os.Stat(filepath.Join(string(home), "token")); !os.IsNotExist(e) {
		t.Fatal("canceled login descendant mutated profile", e)
	}
}
