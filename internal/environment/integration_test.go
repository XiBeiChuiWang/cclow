package environment_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
)

func realEnvironment(t *testing.T, resolvers ...core.SecretResolver) (*environment.Docker, core.AgentConfig) {
	t.Helper()
	socket := os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if socket == "" {
		t.Skip("real Docker integration requires CCLOW_TEST_DOCKER_SOCKET")
	}
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		t.Fatal(e)
	}
	root, e = os.MkdirTemp(root, "test-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	var resolver core.SecretResolver
	if len(resolvers) > 0 {
		resolver = resolvers[0]
	}
	env, e := environment.NewDocker(environment.Options{DataRoot: root, Socket: socket, Secrets: resolver})
	if e != nil {
		t.Fatal(e)
	}
	cfg := config()
	cfg.Execution.Image = os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE")
	if cfg.Execution.Image == "" {
		cfg.Execution.Image = "python:3.12-slim"
	}
	cfg.Execution.UID = os.Getuid()
	cfg.Execution.GID = os.Getgid()
	cfg.Execution.TimeoutSeconds = 3
	return env, cfg
}
func TestRealDockerGeneratedScriptsAndFiles(t *testing.T) {
	env, cfg := realEnvironment(t)
	ctx := context.Background()
	scope := core.NewID("conv")
	execute := func(name, args string) core.ToolResult {
		t.Helper()
		v := invocation(core.NewID("inv"), name, args)
		v.ConversationID = scope
		v.DebugTrace = core.NewToolTrace(v, cfg)
		if e := env.Prepare(ctx, v, cfg); e != nil {
			t.Fatal(e)
		}
		r, e := env.Execute(ctx, v, cfg)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { env.RemoveTask(ctx, v, cfg) })
		return r
	}
	if r := execute("write_file", `{"path":"report.py","content":"import json\nprint(json.dumps({'total':sum([1,2,3])}))\n"}`); r.ExitCode != 0 {
		t.Fatal(r)
	}
	if r := execute("shell", `{"command":"python3 report.py"}`); r.ExitCode != 0 || !strings.Contains(r.Stdout, `"total": 6`) {
		t.Fatal(r)
	}
	if r := execute("shell", `{"command":"printf done > trace.txt"}`); r.ExitCode != 0 ||
		r.WorkspaceChanges == nil || r.WorkspaceChanges.Limited || len(r.WorkspaceChanges.Files) != 1 ||
		r.WorkspaceChanges.Files[0] != (core.WorkspaceChange{Path: "trace.txt", Change: "created"}) {
		t.Fatalf("debug command did not record the workspace change: %+v, changes=%+v", r, r.WorkspaceChanges)
	}
	if r := execute("shell", `{"command":"ln -s /etc/passwd link"}`); r.ExitCode != 0 {
		t.Fatal(r)
	}
	for _, path := range []string{"link", "../etc/passwd", "/etc/passwd"} {
		if r := execute("read_file", string(mustJSON(map[string]string{"path": path}))); r.ExitCode == 0 {
			t.Fatalf("unsafe file path accepted %s: %+v", path, r)
		}
	}
	if r := execute("shell", `{"command":"sleep 20"}`); !r.TimedOut {
		t.Fatal("tool timeout not enforced", r)
	}
	if r := execute("shell", `{"command":"python3 -c 'print(\"a\"*100000)'"}`); !r.Truncated || len(r.Stdout) > 20000 || r.TotalBytes < 100000 {
		t.Fatal("output bounds missing", r)
	}
}
func TestRealDockerShutdownDetachesAndRecoveryCollects(t *testing.T) {
	env, cfg := realEnvironment(t)
	ctx := context.Background()
	v := invocation(core.NewID("inv"), "shell", `{"command":"sleep 0.5; echo original >> marker; cat marker"}`)
	v.ConversationID = core.NewID("conv")
	if e := env.Prepare(ctx, v, cfg); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { env.RemoveTask(ctx, v, cfg) })
	interrupted, stop := context.WithTimeout(ctx, 150*time.Millisecond)
	defer stop()
	if _, e := env.Execute(interrupted, v, cfg); e == nil {
		t.Fatal("execution was not interrupted")
	}
	v.StartAuthorized = true
	time.Sleep(600 * time.Millisecond)
	r, e := env.Execute(ctx, v, cfg)
	if e != nil || r.Stdout != "original\n" {
		t.Fatal("recovery restarted command", r, e)
	}
}

func TestRealDockerPublishedArtifactSurvivesWorkspaceMutation(t *testing.T) {
	env, cfg := realEnvironment(t)
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	files, e := artifact.NewLocal(root)
	if e != nil {
		t.Fatal(e)
	}
	// Use the same managed execution root while adding the artifact collector.
	env, e = environment.NewDocker(environment.Options{Socket: os.Getenv("CCLOW_TEST_DOCKER_SOCKET"), DataRoot: root, Artifacts: files})
	if e != nil {
		t.Fatal(e)
	}
	conv := core.NewID("conv")
	ctx := context.Background()
	run := func(name, args string) core.ToolResult {
		t.Helper()
		v := invocation(core.NewID("inv"), name, args)
		v.ConversationID = conv
		if e := env.Prepare(ctx, v, cfg); e != nil {
			t.Fatal(e)
		}
		r, e := env.Execute(ctx, v, cfg)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { env.RemoveTask(ctx, v, cfg) })
		return r
	}
	run("write_file", `{"path":"report.txt","content":"original"}`)
	published := run("publish_artifact", `{"path":"report.txt"}`)
	if len(published.ArtifactIDs) != 1 {
		t.Fatal(published)
	}
	run("write_file", `{"path":"report.txt","content":"modified"}`)
	file, e := files.Open(ctx, published.ArtifactIDs[0])
	if e != nil {
		t.Fatal(e)
	}
	defer file.Close()
	raw, e := io.ReadAll(file)
	if e != nil || string(raw) != "original" {
		t.Fatal("published bytes changed", string(raw), e)
	}
}

type credentialFunc func(context.Context, string, string, string) (core.SecretValue, error)

func (f credentialFunc) ResolveSecret(ctx context.Context, tenant, purpose, reference string) (core.SecretValue, error) {
	return f(ctx, tenant, purpose, reference)
}
func TestRealDockerRevokedPreparedCredentialCannotStart(t *testing.T) {
	active := true
	resolver := credentialFunc(func(context.Context, string, string, string) (core.SecretValue, error) {
		if !active {
			return core.SecretValue{}, core.Forbidden()
		}
		return core.SecretValue{Value: "cli-value", Version: "v1"}, nil
	})
	env, cfg := realEnvironment(t, resolver)
	cfg.Execution.CLIEnv = map[string]string{"CLI_KEY": "secret:cli"}
	v := invocation(core.NewID("revoke"), "shell", `{"command":"printf side-effect-started"}`)
	if e := env.Prepare(t.Context(), v, cfg); e != nil {
		t.Fatal(e)
	}
	defer env.RemoveTask(context.Background(), v, cfg)
	active = false
	result, e := env.Execute(t.Context(), v, cfg)
	if e != nil || result.Error == nil || strings.Contains(result.Stdout, "side-effect-started") {
		t.Fatalf("revoked prepared task started: result=%+v error=%v", result, e)
	}
}

func TestRealDockerInputFilesAreReadonlyAndConversationScoped(t *testing.T) {
	_, cfg := realEnvironment(t)
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	root, e = os.MkdirTemp(root, "inputs-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	files, e := artifact.NewLocal(root)
	if e != nil {
		t.Fatal(e)
	}
	stored, e := files.Put(t.Context(), core.Artifact{TenantID: "a", ConversationID: "inputs", RunID: "file-one", InvocationID: "file-one", Kind: "input", Filename: "input.txt"}, strings.NewReader("uploaded bytes"))
	if e != nil {
		t.Fatal(e)
	}
	cfg.InputFiles = []core.InputFileRef{{TenantID: "a", ID: "file_one", Filename: "input.txt", ContentID: stored.ID, Size: stored.Size, SHA256: stored.SHA256}}
	docker, e := environment.NewDocker(environment.Options{Socket: os.Getenv("CCLOW_TEST_DOCKER_SOCKET"), DataRoot: root, Artifacts: files})
	if e != nil {
		t.Fatal(e)
	}
	run := func(name, args, conv string, config core.AgentConfig) core.ToolResult {
		t.Helper()
		v := invocation(core.NewID("input"), name, args)
		v.ConversationID = conv
		if e = docker.Prepare(t.Context(), v, config); e != nil {
			t.Fatal(e)
		}
		defer docker.RemoveTask(context.Background(), v, config)
		r, e := docker.Execute(t.Context(), v, config)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	if r := run("read_file", `{"path":"inputs/file_one"}`, "input-conv", cfg); r.ExitCode != 0 || !strings.Contains(r.Stdout, "uploaded bytes") {
		t.Fatal(r)
	}
	if r := run("shell", `{"command":"printf changed >/inputs/file_one"}`, "input-conv", cfg); r.ExitCode == 0 {
		t.Fatal("input mount was writable")
	}
	other := cfg
	other.InputFiles = nil
	if r := run("shell", `{"command":"cat /inputs/file_one"}`, "different-conv", other); r.ExitCode == 0 {
		t.Fatal("input leaked to unrelated conversation")
	}
}

func TestRealDockerExplicitRetryUsesAnotherTask(t *testing.T) {
	env, cfg := realEnvironment(t)
	original := invocation(core.NewID("logical"), "shell", `{"command":"printf 'effect\\n' >>effects.txt; wc -l <effects.txt"}`)
	original.ConversationID = core.NewID("retry-conv")
	if e := env.Prepare(t.Context(), original, cfg); e != nil {
		t.Fatal(e)
	}
	defer env.RemoveTask(context.Background(), original, cfg)
	first, e := env.Execute(t.Context(), original, cfg)
	if e != nil || strings.TrimSpace(first.Stdout) != "1" {
		t.Fatal(first, e)
	}
	retry := original
	retry.ExecutionAttemptID = core.NewID("execution")
	retry.StartAuthorized = false
	if e = env.Prepare(t.Context(), retry, cfg); e != nil {
		t.Fatal(e)
	}
	defer env.RemoveTask(context.Background(), retry, cfg)
	second, e := env.Execute(t.Context(), retry, cfg)
	if e != nil || strings.TrimSpace(second.Stdout) != "2" {
		t.Fatal("explicit retry collected or reused old task", second, e)
	}
}
