//go:build linux || darwin

package environment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
)

// Local is a trusted-host executor, not an operating-system sandbox.
// Only current-process jobs can be canceled. Durable claims are never replayed.
type Local struct {
	storage *Docker // Storage helpers only; no Docker transport or requests.
	path    string
	mu      sync.Mutex
	jobs    map[string]*localJob
}
type localJob struct {
	cancel context.CancelFunc
	done   chan struct{}
	result core.ToolResult
	err    error
}
type localRecord struct {
	Fingerprint      string                 `json:"fingerprint"`
	Result           core.ToolResult        `json:"result"`
	Artifacts        []core.Artifact        `json:"artifacts,omitempty"`
	WorkspaceChanges *core.WorkspaceChanges `json:"workspace_changes,omitempty"`
}

func NewLocal(o Options) (*Local, error) {
	if o.DataRoot == "" {
		return nil, fmt.Errorf("execution data_root is required")
	}
	root, e := filepath.Abs(o.DataRoot)
	if e != nil {
		return nil, e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return nil, e
	}
	return &Local{storage: &Docker{cliAuth: o.CLIAuthResolver, root: root, secrets: o.Secrets, artifacts: o.Artifacts}, path: os.Getenv("PATH"), jobs: map[string]*localJob{}}, nil
}
func (l *Local) Definitions(cfg core.AgentConfig) []core.ToolDefinition {
	return l.storage.Definitions(cfg)
}
func (l *Local) locations(v core.ToolInvocation) (workspace, output, home string) {
	return filepath.Join(l.storage.root, "workspaces", scoped(v.TenantID), scoped(v.ConversationID)), filepath.Join(l.storage.root, "tasks", scoped(v.TenantID), scoped(v.ExecutionID())), filepath.Join(l.storage.root, "sessions", scoped(v.TenantID), scoped(v.ConversationID), "home")
}
func localFingerprint(v core.ToolInvocation, cfg core.AgentConfig) string {
	raw, _ := json.Marshal([]any{v.TenantID, v.ConversationID, v.RunID, v.ExecutionID(), v.ToolCall, cfg.Execution, cfg.InputFiles})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (l *Local) validate(v core.ToolInvocation, cfg core.AgentConfig) error {
	x := cfg.Execution
	if v.TenantID == "" || v.ConversationID == "" || v.RunID == "" || v.ExecutionID() == "" || v.TenantID != cfg.TenantID || x == nil || core.ExecutionDriver(x) != "local" {
		return core.NotFound()
	}
	if x.TimeoutSeconds < 1 || x.TimeoutSeconds > 86400 || x.Image != "" || x.Network != "" || x.UID != 0 || x.GID != 0 || x.MemoryMiB != 0 || x.CPUMillis != 0 || x.PIDs != 0 || len(x.CLIMounts) > 0 {
		return core.Invalid("INVALID_LOCAL_ENVIRONMENT", "local execution does not support container settings")
	}
	if e := validateCall(v.ToolCall); e != nil {
		return core.Invalid("INVALID_TOOL_ARGUMENTS", e.Error())
	}
	return nil
}
func localCreate(path string, data []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	return closeErr
}
func localSnapshot(path string, record localRecord) error {
	raw, e := json.Marshal(record)
	if e != nil {
		return e
	}
	temp := path + "." + core.NewID("tmp")
	if e = localCreate(temp, raw); e != nil {
		return e
	}
	defer os.Remove(temp)
	return os.Rename(temp, path)
}
func (l *Local) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := l.validate(v, cfg); e != nil {
		return e
	}
	workspace, output, home := l.locations(v)
	root, e := os.OpenRoot(l.storage.root)
	if e != nil {
		return e
	}
	defer root.Close()
	for _, dir := range []string{workspace, output, home, filepath.Join(home, ".config"), filepath.Join(home, ".cache"), filepath.Join(home, ".local", "share"), filepath.Join(filepath.Dir(home), "tmp")} {
		relative, _ := filepath.Rel(l.storage.root, dir)
		if e = root.MkdirAll(relative, 0700); e != nil {
			return e
		}
		resolved, e := filepath.EvalSymlinks(dir)
		if e != nil || resolved != dir {
			return core.Invalid("INVALID_WORKSPACE", "managed directories must not be symbolic links")
		}
	}
	fingerprint := localFingerprint(v, cfg)
	path := filepath.Join(output, "local-prepared")
	if e = localCreate(path, []byte(fingerprint)); e != nil && !errors.Is(e, os.ErrExist) {
		return e
	}
	raw, e := os.ReadFile(path)
	if e != nil || string(raw) != fingerprint {
		return unknown()
	}
	if v.StartAuthorized {
		return nil
	}
	return l.stageLocalInputs(ctx, v, cfg, workspace)
}
func (l *Local) completed(output, fingerprint string) (core.ToolResult, bool, error) {
	raw, e := os.ReadFile(filepath.Join(output, "local-result.json"))
	if errors.Is(e, os.ErrNotExist) {
		return core.ToolResult{}, false, nil
	}
	if e != nil || len(raw) > 512<<10 {
		return core.ToolResult{}, false, unknown()
	}
	var record localRecord
	if json.Unmarshal(raw, &record) != nil || record.Fingerprint != fingerprint {
		return core.ToolResult{}, false, unknown()
	}
	record.Result.Artifacts = record.Artifacts
	record.Result.WorkspaceChanges = record.WorkspaceChanges
	return record.Result, true, nil
}
func (l *Local) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	if e := l.validate(v, cfg); e != nil {
		return core.ToolResult{}, e
	}
	workspace, output, _ := l.locations(v)
	fingerprint := localFingerprint(v, cfg)
	l.mu.Lock()
	raw, e := os.ReadFile(filepath.Join(output, "local-prepared"))
	if e != nil || string(raw) != fingerprint {
		l.mu.Unlock()
		return core.ToolResult{}, unknown()
	}
	if r, ok, e := l.completed(output, fingerprint); ok || e != nil {
		l.mu.Unlock()
		return r, e
	}
	if job := l.jobs[output]; job != nil {
		l.mu.Unlock()
		select {
		case <-job.done:
			return job.result, job.err
		case <-ctx.Done():
			return core.ToolResult{}, ctx.Err()
		}
	}
	if v.StartAuthorized {
		l.mu.Unlock()
		return core.ToolResult{}, unknown()
	}
	if e = ctx.Err(); e != nil {
		l.mu.Unlock()
		return core.ToolResult{}, e
	}
	scope := core.CurrentCallScope(ctx)
	scope.RunID = v.RunID
	ctx = core.WithCallScope(ctx, scope)
	env, values, e := l.processEnv(ctx, v, cfg.Execution)
	if e != nil {
		l.mu.Unlock()
		return core.ToolResult{ExitCode: 1, Error: core.AsError(e), Stderr: core.AsError(e).Message}, nil
	}
	if e = localCreate(filepath.Join(output, "local-started"), []byte(fingerprint)); e != nil {
		l.mu.Unlock()
		return core.ToolResult{}, unknown()
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.Execution.TimeoutSeconds)*time.Second)
	job := &localJob{cancel: cancel, done: make(chan struct{})}
	l.jobs[output] = job
	l.mu.Unlock()
	tracker := startWorkspaceTrace(runCtx, v, workspace)
	defer tracker.close()
	result := l.run(runCtx, v, cfg, env, values)
	cancel()
	if len(cfg.Execution.CLIAuth) > 0 {
		for _, item := range env {
			if strings.HasPrefix(item, "HOME=") {
				if profileValues, pe := ProfileCredentialValues(strings.TrimPrefix(item, "HOME=")); pe == nil {
					values = append(values, profileValues...)
				} else {
					result = core.ToolResult{ExitCode: 1, Error: core.AsError(pe), Stderr: "CLI profile could not be inspected; private output withheld"}
				}
			}
		}
	}

	redactLocalResult(&result, values)
	setWorkspaceTrace(runCtx, v, &result, tracker, values)

	if job.err == nil {
		if e = l.storage.importArtifacts(context.WithoutCancel(ctx), v, cfg, &result); e != nil {
			job.err = e
		}
	}
	if job.err == nil {
		job.err = localSnapshot(filepath.Join(output, "local-result.json"), localRecord{Fingerprint: fingerprint, Result: result, Artifacts: result.Artifacts, WorkspaceChanges: result.WorkspaceChanges})
	}
	job.result = result
	l.mu.Lock()
	close(job.done)
	delete(l.jobs, output)
	l.mu.Unlock()
	return result, job.err
}
func (l *Local) Cancel(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	if e := l.validate(v, cfg); e != nil {
		return core.ToolResult{}, e
	}
	_, output, _ := l.locations(v)
	fingerprint := localFingerprint(v, cfg)
	prepared, readErr := os.ReadFile(filepath.Join(output, "local-prepared"))
	if readErr == nil && string(prepared) != fingerprint || readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return core.ToolResult{}, unknown()
	}
	l.mu.Lock()
	job := l.jobs[output]
	if job != nil {
		job.cancel()
	}
	l.mu.Unlock()
	if job != nil {
		select {
		case <-job.done:
			return job.result, job.err
		case <-ctx.Done():
			return core.ToolResult{}, unknown()
		}
	}
	r, ok, e := l.completed(output, localFingerprint(v, cfg))
	if ok || e != nil {
		return r, e
	}
	if !v.StartAuthorized {
		if _, e := os.Stat(filepath.Join(output, "local-started")); errors.Is(e, os.ErrNotExist) {
			return core.ToolResult{Canceled: true, ExitCode: 130}, nil
		}
	}
	return core.ToolResult{}, unknown()
}
func (l *Local) RemoveTask(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	if e := l.validate(v, cfg); e != nil {
		return e
	}
	_, output, _ := l.locations(v)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.jobs[output] != nil {
		return core.Conflict("EXECUTION_RUNNING", "task is still running")
	}
	return ctx.Err() // Local claims/results are intentionally retained to prevent replay.
}
func (l *Local) processEnv(ctx context.Context, v core.ToolInvocation, x *core.ExecutionConfig) ([]string, []string, error) {
	_, _, home := l.locations(v)
	tenant := v.TenantID
	temp := filepath.Join(filepath.Dir(home), "tmp")
	cache := filepath.Join(home, ".cache")
	envPath := l.path
	if x.CLIRoot != "" {
		envPath = filepath.Join(x.CLIRoot, "bin") + string(os.PathListSeparator) + envPath
	}
	env := []string{"PATH=" + envPath, "TMPDIR=" + temp, "TMP=" + temp, "TEMP=" + temp, "HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_CACHE_HOME=" + filepath.Join(home, ".cache"), "XDG_DATA_HOME=" + filepath.Join(home, ".local", "share")}
	values := []string{}
	for key, ref := range x.CLIEnv {
		if key == "" || strings.ContainsAny(key, "=\x00") || key == "HOME" || key == "PATH" || key == "TMPDIR" || key == "TMP" || key == "TEMP" || strings.HasPrefix(key, "XDG_") || strings.HasPrefix(key, "CCLOW_") {
			return nil, nil, core.Invalid("INVALID_CLI_ENV", "reserved local environment name")
		}
		value, e := secret.Resolve(ctx, l.storage.secrets, tenant, "cli", ref)
		if e != nil {
			return nil, nil, core.Invalid("CLI_SECRET_UNAVAILABLE", "CLI secret environment reference is unset")
		}
		env = append(env, key+"="+value.Value)
		if value.Value != "" {
			values = append(values, value.Value)
		}
	}
	material, e := l.storage.cliAuthMaterial(ctx, tenant, core.CurrentCallScope(ctx).RunID, x)
	if e != nil {
		return nil, nil, e
	}
	env, authValues := authEnvironment(env, material, material.Profile)
	for i, item := range env {
		if strings.HasPrefix(item, "XDG_CACHE_HOME=") {
			env[i] = "XDG_CACHE_HOME=" + cache
		}
	}
	values = append(values, authValues...)
	if material.Profile != "" {
		profileValues, e := ProfileCredentialValues(material.Profile)
		if e != nil {
			return nil, nil, e
		}
		values = append(values, profileValues...)
	}
	return env, values, nil
}
func localRedact(s string, values []string) string {
	for _, v := range values {
		s = strings.ReplaceAll(s, v, "[REDACTED]")
	}
	return s
}
func redactLocalResult(r *core.ToolResult, values []string) {
	r.Stdout = localRedact(r.Stdout, values)
	r.Stderr = localRedact(r.Stderr, values)
	if len(r.Data) > 0 {
		var data any
		decoder := json.NewDecoder(bytes.NewReader(r.Data))
		decoder.UseNumber()
		if decoder.Decode(&data) == nil {
			var walk func(any) any
			walk = func(v any) any {
				switch x := v.(type) {
				case string:
					return localRedact(x, values)
				case []any:
					for i := range x {
						x[i] = walk(x[i])
					}
				case map[string]any:
					clean := make(map[string]any, len(x))
					for k, value := range x {
						clean[localRedact(k, values)] = walk(value)
					}
					return clean
				}
				return v
			}
			r.Data, _ = json.Marshal(walk(data))
		}
	}
}
