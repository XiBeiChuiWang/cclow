//go:build linux || darwin

package environment_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
)

type localSecrets struct{}

func (localSecrets) ResolveSecret(_ context.Context, tenant, purpose, ref string) (core.SecretValue, error) {
	if tenant != "a" || purpose != "cli" || ref != "secret:cli" {
		return core.SecretValue{}, core.NotFound()
	}
	return core.SecretValue{Value: "demo-private-token", Version: "1"}, nil
}
func localFixture(t *testing.T) (*environment.Local, core.AgentConfig, string, core.ArtifactStore) {
	t.Helper()
	root := t.TempDir()
	store, err := artifact.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	env, err := environment.NewLocal(environment.Options{DataRoot: root, Secrets: localSecrets{}, Artifacts: store})
	if err != nil {
		t.Fatal(err)
	}
	return env, core.AgentConfig{TenantID: "a", AgentID: "agent", Execution: &core.ExecutionConfig{Driver: "local", TimeoutSeconds: 5}}, root, store
}
func localCall(t *testing.T, env *environment.Local, cfg core.AgentConfig, name string, args any) (core.ToolResult, core.ToolInvocation) {
	t.Helper()
	raw, _ := json.Marshal(args)
	v := invocation(core.NewID("inv"), name, string(raw))
	if err := env.Prepare(t.Context(), v, cfg); err != nil {
		t.Fatal(err)
	}
	r, err := env.Execute(t.Context(), v, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return r, v
}
func TestLocalFilesGeneratedScriptAndImmutableArtifact(t *testing.T) {
	env, cfg, _, store := localFixture(t)
	if r, _ := localCall(t, env, cfg, "write_file", map[string]string{"path": "report.py", "content": "print(sum([1,2,3]))\n"}); r.ExitCode != 0 {
		t.Fatal(r)
	}
	if python, err := exec.LookPath("python3"); err == nil {
		r, _ := localCall(t, env, cfg, "process_exec", core.ProcessRequest{Command: []string{python, "report.py"}, Input: json.RawMessage(`{}`)})
		if r.ExitCode != 0 || r.Stdout != "6\n" {
			t.Fatal(r)
		}
	}
	r, _ := localCall(t, env, cfg, "edit_file", map[string]string{"path": "report.py", "old_text": "[1,2,3]", "new_text": "[1,2,4]"})
	if r.ExitCode != 0 {
		t.Fatal(r)
	}
	r, _ = localCall(t, env, cfg, "publish_artifact", map[string]string{"path": "report.py"})
	if r.ExitCode != 0 || len(r.ArtifactIDs) != 1 {
		t.Fatal(r)
	}
	localCall(t, env, cfg, "write_file", map[string]string{"path": "report.py", "content": "changed"})
	f, err := store.Open(t.Context(), r.ArtifactIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	raw, _ := io.ReadAll(f)
	if string(raw) != "print(sum([1,2,4]))\n" {
		t.Fatal(string(raw))
	}
	for _, p := range []string{"../outside", "/etc/passwd", "link"} {
		if p == "link" {
			localCall(t, env, cfg, "shell", map[string]string{"command": "ln -s /etc/passwd link"})
		}
		r, _ = localCall(t, env, cfg, "read_file", map[string]string{"path": p})
		if r.ExitCode == 0 {
			t.Fatalf("unsafe path %s: %+v", p, r)
		}
	}
	r, _ = localCall(t, env, cfg, "write_file", map[string]string{"path": "report.py", "content": "bad", "expected_sha256": strings.Repeat("0", 64)})
	if r.ExitCode == 0 {
		t.Fatal("stale write accepted")
	}
}

func TestLocalDebugShowsWorkspaceChangesAndRedactsPaths(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	for _, path := range []string{"edited.txt", "deleted.txt"} {
		result, _ := localCall(t, env, cfg, "write_file", map[string]string{"path": path, "content": "original"})
		if result.ExitCode != 0 || result.WorkspaceChanges != nil {
			t.Fatalf("normal execution should not have debug changes: %+v", result)
		}
	}
	cfg.Execution.CLIEnv = map[string]string{"TOKEN": "secret:cli"}
	v := invocation(core.NewID("inv"), "shell", `{"command":"printf changed > edited.txt; rm deleted.txt; touch \"$TOKEN.txt\"; printf '%s' \"$TOKEN\""}`)
	v.DebugTrace = core.NewToolTrace(v, cfg)
	if err := env.Prepare(t.Context(), v, cfg); err != nil {
		t.Fatal(err)
	}
	expected := []core.WorkspaceChange{
		{Path: "deleted.txt", Change: "deleted"},
		{Path: "[REDACTED].txt", Change: "created"},
		{Path: "edited.txt", Change: "modified"},
	}
	for _, authorized := range []bool{false, true} {
		v.StartAuthorized = authorized
		result, err := env.Execute(t.Context(), v, cfg)
		if err != nil || result.ExitCode != 0 || result.Stdout != "[REDACTED]" ||
			result.WorkspaceChanges == nil || result.WorkspaceChanges.Limited || !slices.Equal(result.WorkspaceChanges.Files, expected) {
			t.Fatalf("unexpected debug result, authorized=%v: %+v changes=%+v err=%v", authorized, result, result.WorkspaceChanges, err)
		}
	}
}
func TestLocalDoesNotReplayCompletedOrUnknownCalls(t *testing.T) {
	env, cfg, root, _ := localFixture(t)
	r, v := localCall(t, env, cfg, "shell", map[string]string{"command": "echo once >> count; cat count"})
	if r.Stdout != "once\n" {
		t.Fatal(r)
	}
	v.StartAuthorized = true
	again, err := environment.NewLocal(environment.Options{DataRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	r, err = again.Execute(t.Context(), v, cfg)
	if err != nil || r.Stdout != "once\n" {
		t.Fatal(r, err)
	}
	filepath.WalkDir(filepath.Join(root, "tasks"), func(p string, d os.DirEntry, e error) error {
		if e == nil && d.Name() == "local-result.json" {
			return os.Remove(p)
		}
		return e
	})
	if _, err = again.Execute(t.Context(), v, cfg); core.AsError(err).Code != "EXECUTION_UNKNOWN" {
		t.Fatalf("lost result replayed: %v", err)
	}
	r, _ = localCall(t, env, cfg, "read_file", map[string]string{"path": "count"})
	if r.Stdout != "once\n" {
		t.Fatal("business side effect repeated", r)
	}
}
func TestLocalEnvironmentFilteringAndScopedHome(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	t.Setenv("CCLOW_PLATFORM_SECRET", "must-not-inherit")
	cfg.Execution.CLIEnv = map[string]string{"CLI_TOKEN": "secret:cli"}
	r, _ := localCall(t, env, cfg, "shell", map[string]string{"command": `printf '%s|%s|%s' "$CCLOW_PLATFORM_SECRET" "$CLI_TOKEN" "$HOME"`})
	if r.ExitCode != 0 || !strings.HasPrefix(r.Stdout, "|[REDACTED]|") || strings.Contains(r.Stdout, "demo-private-token") {
		t.Fatal(r)
	}
	home := strings.Split(r.Stdout, "|")[2]
	other := cfg
	other.TenantID = "b"
	other.Execution = &core.ExecutionConfig{Driver: "local", TimeoutSeconds: 5}
	v := invocation(core.NewID("inv"), "shell", `{"command":"printf %s \"$HOME\""}`)
	v.TenantID = "b"
	if err := env.Prepare(t.Context(), v, other); err != nil {
		t.Fatal(err)
	}
	out, err := env.Execute(t.Context(), v, other)
	if err != nil || out.Stdout == home {
		t.Fatal(out, err)
	}
}
func TestLocalTimeoutOutputAndCancel(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	cfg.Execution.TimeoutSeconds = 1
	r, _ := localCall(t, env, cfg, "shell", map[string]string{"command": "sleep 20"})
	if !r.TimedOut || r.ExitCode == 0 {
		t.Fatal(r)
	}
	r, _ = localCall(t, env, cfg, "shell", map[string]string{"command": "head -c 100000 /dev/zero"})
	if !r.Truncated || r.TotalBytes != 100000 || len(r.Stdout) > 16384 {
		t.Fatal(r.TotalBytes, len(r.Stdout), r.Truncated)
	}
	cfg.Execution.TimeoutSeconds = 5
	v := invocation(core.NewID("inv"), "shell", `{"command":"echo started > ready; sleep 20"}`)
	if err := env.Prepare(t.Context(), v, cfg); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := env.Execute(t.Context(), v, cfg); done <- err }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		r, _ = localCall(t, env, cfg, "read_file", map[string]string{"path": "ready"})
		if r.Stdout == "started\n" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	r, err := env.Cancel(t.Context(), v, cfg)
	if err != nil || !r.Canceled {
		t.Fatal(r, err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel left child running")
	}
}

func TestLocalCancelRejectsChangedInvocationScope(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	v := invocation("same", "shell", `{"command":"true"}`)
	if err := env.Prepare(t.Context(), v, cfg); err != nil {
		t.Fatal(err)
	}
	v.ConversationID = "another"
	if _, err := env.Cancel(t.Context(), v, cfg); err == nil {
		t.Fatal("changed invocation scope accepted")
	}
}
func TestExecutorRejectsDisabledDriversWithoutDockerAccess(t *testing.T) {
	env, err := environment.NewExecutor(environment.Options{DataRoot: t.TempDir(), Socket: "/nonexistent/docker.sock"}, []string{"local"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := core.AgentConfig{TenantID: "a", Execution: &core.ExecutionConfig{TimeoutSeconds: 1}}
	v := invocation("old", "shell", `{"command":"true"}`)
	if err = env.Prepare(t.Context(), v, cfg); core.AsError(err).Code != "EXECUTION_DRIVER_DISABLED" {
		t.Fatal(err)
	}
	cfg.Execution.Driver = "local"
	if err = env.Prepare(t.Context(), v, cfg); err != nil {
		t.Fatal(err)
	}
	r, err := env.Execute(t.Context(), v, cfg)
	if err != nil || r.ExitCode != 0 {
		t.Fatal(r, err)
	}
}
func TestLocalInputCopiesUseCommittedContent(t *testing.T) {
	env, cfg, _, store := localFixture(t)
	content, err := store.Put(t.Context(), core.Artifact{TenantID: "a", ConversationID: "conv", RunID: "run", InvocationID: "upload", Kind: "input", Filename: "note.txt"}, strings.NewReader("original input"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.InputFiles = []core.InputFileRef{{ID: "file_note", TenantID: "a", ContentID: content.ID, Size: content.Size, SHA256: content.SHA256}}
	r, _ := localCall(t, env, cfg, "read_file", map[string]string{"path": "inputs/file_note"})
	if r.ExitCode != 0 || r.Stdout != "original input" {
		t.Fatal(r)
	}
	r, _ = localCall(t, env, cfg, "write_file", map[string]string{"path": "inputs/file_note", "content": "changed"})
	if r.ExitCode == 0 {
		t.Fatal("input accepted write")
	}
}

func TestLocalRedactsJSONKeysAndSecretsAcrossVisibleBoundary(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	cfg.Execution.CLIEnv = map[string]string{"CLI_TOKEN": "secret:cli"}
	r, _ := localCall(t, env, cfg, "process_exec", core.ProcessRequest{Command: []string{"/bin/sh", "-c", `printf '{"%s":"ok","nested":{"%s":1}}' "$CLI_TOKEN" "$CLI_TOKEN"`}, Input: json.RawMessage(`{}`)})
	if r.ExitCode != 0 || strings.Contains(string(r.Data), "demo-private-token") {
		t.Fatalf("JSON key leaked credential: %s", r.Data)
	}
}
func TestLocalRedactsSecretsBeforeVisibleTruncation(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	cfg.Execution.CLIEnv = map[string]string{"CLI_TOKEN": "secret:cli"}
	r, _ := localCall(t, env, cfg, "shell", map[string]string{"command": `printf '%16380s' '' | tr ' ' x; printf '%s' "$CLI_TOKEN"`})
	if strings.Contains(r.Stdout, "demo") || len(r.Stdout) > 16384 {
		t.Fatal("credential prefix leaked at visible boundary", r.Stdout[len(r.Stdout)-16:])
	}
}
func TestLocalConcurrentCompareAndWriteAllowsOnlyOneWinner(t *testing.T) {
	env, cfg, root, _ := localFixture(t)
	initial := strings.Repeat("o", 512<<10)
	localCall(t, env, cfg, "write_file", map[string]string{"path": "shared.txt", "content": initial})
	sum := sha256.Sum256([]byte(initial))
	expected := hex.EncodeToString(sum[:])
	start := make(chan struct{})
	results := make(chan core.ToolResult, 16)
	failures := make(chan error, 16)
	// Independent executor instances share a data root, as can occur during handover.
	for i := 0; i < 16; i++ {
		args, _ := json.Marshal(map[string]string{"path": "shared.txt", "content": strings.Repeat(fmt.Sprint(i), 128<<10), "expected_sha256": expected})
		v := invocation(core.NewID("compare"), "write_file", string(args))
		if err := env.Prepare(t.Context(), v, cfg); err != nil {
			t.Fatal(err)
		}
		worker, err := environment.NewLocal(environment.Options{DataRoot: root})
		if err != nil {
			t.Fatal(err)
		}
		go func(v core.ToolInvocation) {
			<-start
			r, err := worker.Execute(t.Context(), v, cfg)
			if err != nil {
				failures <- err
			}
			results <- r
		}(v)
	}
	close(start)
	winners := 0
	for i := 0; i < 16; i++ {
		if r := <-results; r.ExitCode == 0 {
			winners++
		}
	}
	if len(failures) > 0 {
		t.Fatal(<-failures)
	}
	if winners != 1 {
		t.Fatalf("compare-and-write winners=%d; want one", winners)
	}
}

func TestLocalRedactsSecretAtSavedLogBoundary(t *testing.T) {
	env, cfg, _, store := localFixture(t)
	cfg.Execution.CLIEnv = map[string]string{"CLI_TOKEN": "secret:cli"}
	r, _ := localCall(t, env, cfg, "shell", map[string]string{"command": `head -c 20971516 /dev/zero | tr '\000' x; printf '%s' "$CLI_TOKEN"`})
	if r.ExitCode != 0 {
		t.Fatal(r)
	}
	found := false
	for _, a := range r.Artifacts {
		if a.Kind != "log-stdout" {
			continue
		}
		found = true
		f, e := store.Open(t.Context(), a.ID)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Seek(-64, io.SeekEnd); e != nil {
			t.Fatal(e)
		}
		tail, _ := io.ReadAll(f)
		f.Close()
		if strings.Contains(string(tail), "demo") {
			t.Fatalf("credential prefix persisted at log boundary: %q", tail)
		}
		if a.Size > 20<<20 {
			t.Fatal("saved log exceeds bound", a.Size)
		}
	}
	if !found {
		t.Fatal("missing stdout artifact")
	}
}

func TestLocalSessionStateIsSeparateWithinProject(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	run := func(conversation string) string {
		t.Helper()
		v := invocation(core.NewID("inv"), "shell", `{"command":"test -d \"$TMPDIR\" && test -d \"$XDG_CACHE_HOME\" && printf '%s|%s|%s|%s' \"$PWD\" \"$HOME\" \"$XDG_CACHE_HOME\" \"$TMPDIR\""}`)
		v.ConversationID = conversation
		if err := env.Prepare(t.Context(), v, cfg); err != nil {
			t.Fatal(err)
		}
		out, err := env.Execute(t.Context(), v, cfg)
		if err != nil || out.ExitCode != 0 {
			t.Fatalf("session directories unavailable: %+v, %v", out, err)
		}
		return out.Stdout
	}
	first, second := strings.Split(run("first"), "|"), strings.Split(run("second"), "|")
	if len(first) != 4 || len(second) != 4 {
		t.Fatalf("expected four paths: %v, %v", first, second)
	}
	for i, path := range first {
		if path == "" || path == second[i] {
			t.Fatalf("shared session path: %v, %v", first, second)
		}
	}
	if strings.Join(first, "|") != run("first") {
		t.Fatal("session paths did not persist")
	}
}

func TestLocalScriptCanCallConfiguredCLIByName(t *testing.T) {
	env, cfg, _, _ := localFixture(t)
	installed := filepath.Join(t.TempDir(), "versioned-binary")
	if err := os.WriteFile(installed, []byte("#!/bin/sh\nprintf 'configured-cli\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg.CLICommands = []core.CLICommand{{ID: "my-tool", Name: "configured-tool", Command: []string{installed}}}
	result, _ := localCall(t, env, cfg, "shell", map[string]string{"command": "configured-tool"})
	if result.ExitCode != 0 || result.Stdout != "configured-cli\n" {
		t.Fatalf("configured CLI not on the task path: %+v", result)
	}
}
