// Package environment runs generated code only in tenant-scoped Docker tasks.
package environment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
)

type Options struct {
	TenantID                                string
	CLIAuthResolver                         core.CLIAuthResolver
	Secrets                                 core.SecretResolver
	Artifacts                               core.ArtifactStore
	DataRoot, Socket, BaseURL, DockerBinary string
	Client                                  *http.Client
}
type Docker struct {
	cliAuth        core.CLIAuthResolver
	secrets        core.SecretResolver
	artifacts      core.ArtifactStore
	root, base     string
	socket, binary string
	client         *http.Client
}

var _ core.ToolExecutor = (*Docker)(nil)

func NewDocker(o Options) (*Docker, error) {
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
	c := o.Client
	base := o.BaseURL
	if base == "" {
		base = "http://docker"
		if o.Socket == "" {
			o.Socket = "/var/run/docker.sock"
		}
		if !filepath.IsAbs(o.Socket) {
			return nil, fmt.Errorf("Docker socket must be absolute")
		}
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		socket := o.Socket
		c = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		}, MaxIdleConns: 32, IdleConnTimeout: time.Minute}}
	}
	if c == nil {
		c = &http.Client{Timeout: 15 * time.Second}
	}
	return &Docker{cliAuth: o.CLIAuthResolver, secrets: o.Secrets, root: root, base: strings.TrimRight(base, "/"), client: c, artifacts: o.Artifacts, socket: o.Socket, binary: o.DockerBinary}, nil
}
func scoped(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
func taskName(v core.ToolInvocation) string {
	return "cclow-" + scoped(v.TenantID, v.ConversationID, v.ExecutionID())[:48]
}
func TaskLabels(v core.ToolInvocation, cfg core.AgentConfig) map[string]string {
	raw, _ := json.Marshal(struct {
		Call      core.ToolCall
		Execution *core.ExecutionConfig
	}{v.ToolCall, cfg.Execution})
	return map[string]string{"cclow.scope": scoped(v.TenantID, v.ConversationID, v.RunID), "cclow.invocation": v.ID, "cclow.execution": v.ExecutionID(), "cclow.request": scoped(string(raw))}
}
func unknown() error {
	return &core.Error{Code: "EXECUTION_UNKNOWN", Message: "external execution cannot be confirmed; automatic restart is unsafe", HTTPStatus: 409, Stage: "environment"}
}
func unavailable() error {
	return &core.Error{Code: "ENVIRONMENT_UNAVAILABLE", Message: "execution environment is unavailable", HTTPStatus: 503, Stage: "environment", Retryable: true}
}

type containerInfo struct {
	Mounts []struct {
		Source      string
		Destination string
	}
	ID     string `json:"Id"`
	Config struct {
		Labels map[string]string
		Env    []string
	}
	State struct {
		Status    string
		Running   bool
		ExitCode  int
		StartedAt string
		OOMKilled bool
	}
}

func (d *Docker) request(ctx context.Context, method, path string, in any) (int, []byte, error) {
	var reader io.Reader
	if in != nil {
		raw, e := json.Marshal(in)
		if e != nil {
			return 0, nil, e
		}
		reader = bytes.NewReader(raw)
	}
	call, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(call, method, d.base+path, reader)
	if e != nil {
		return 0, nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := d.client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, unavailable()
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if e != nil {
		return 0, nil, unavailable()
	}
	if len(raw) > 2<<20 {
		return 0, nil, unavailable()
	}
	return res.StatusCode, raw, nil
}
func (d *Docker) inspect(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (containerInfo, bool, error) {
	var c containerInfo
	status, raw, e := d.request(ctx, "GET", "/v1.47/containers/"+taskName(v)+"/json", nil)
	if e != nil {
		return c, false, e
	}
	if status == 404 {
		return c, false, nil
	}
	if status != 200 || json.Unmarshal(raw, &c) != nil {
		return c, false, unavailable()
	}
	for k, want := range TaskLabels(v, cfg) {
		if c.Config.Labels[k] != want {
			return c, false, unknown()
		}
	}
	return c, true, nil
}
func (d *Docker) Ping(ctx context.Context) error {
	status, raw, e := d.request(ctx, "GET", "/version", nil)
	if e != nil {
		return e
	}
	var version struct{ APIVersion, MinAPIVersion string }
	if status != 200 || json.Unmarshal(raw, &version) != nil {
		return unavailable()
	}
	number := func(v string) int {
		a, b, ok := strings.Cut(v, ".")
		if !ok {
			return 0
		}
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		return x*1000 + y
	}
	if number(version.APIVersion) < 1047 || number(version.MinAPIVersion) > 1047 {
		return fmt.Errorf("Docker Engine must support API v1.47")
	}
	return nil
}
func (d *Docker) directories(v core.ToolInvocation, uid, gid int) (string, string, error) {
	workspace := filepath.Join(d.root, "workspaces", scoped(v.TenantID), scoped(v.ConversationID))
	output := filepath.Join(d.root, "tasks", scoped(v.TenantID), scoped(v.ExecutionID()))
	for _, dir := range []string{workspace, output} {
		if e := os.MkdirAll(dir, 0750); e != nil {
			return "", "", e
		}
		if os.Geteuid() == 0 {
			if e := os.Chown(dir, uid, gid); e != nil {
				return "", "", e
			}
		}
	}
	return workspace, output, nil
}
func (d *Docker) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	if cfg.Execution == nil || v.TenantID != cfg.TenantID {
		return core.NotFound()
	}
	if e := validateCall(v.ToolCall); e != nil {
		return core.Invalid("INVALID_TOOL_ARGUMENTS", e.Error())
	}
	if _, exists, e := d.inspect(ctx, v, cfg); e != nil {
		return e
	} else if exists {
		return nil
	}
	if v.StartAuthorized {
		return unknown()
	}
	definition, e := d.containerDefinition(ctx, v, cfg)
	if e != nil {
		return e
	}
	status, _, e := d.request(ctx, "POST", "/v1.47/containers/create?name="+url.QueryEscape(taskName(v)), definition)
	if e != nil {
		return e
	}
	if status == 409 {
		_, exists, e := d.inspect(ctx, v, cfg)
		if e == nil && exists {
			return nil
		}
		return unknown()
	}
	if status != 201 {
		return unavailable()
	}
	return nil
}

func (d *Docker) containerDefinition(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (map[string]any, error) {
	if cfg.Execution == nil || cfg.TenantID != v.TenantID {
		return nil, core.NotFound()
	}
	x := cfg.Execution
	if x.UID <= 0 || x.GID < 0 || x.Image == "" || x.MemoryMiB < 32 || x.PIDs < 1 || x.CPUMillis < 1 || x.TimeoutSeconds < 1 {
		return nil, core.Invalid("INVALID_ENVIRONMENT", "execution policy is incomplete")
	}
	_, imageDigest, pinned := strings.Cut(x.Image, "@sha256:")
	decoded, decodeErr := hex.DecodeString(imageDigest)
	if !pinned || decodeErr != nil || len(decoded) != 32 {
		return nil, core.Invalid("INVALID_ENVIRONMENT", "execution image must be pinned by digest")
	}
	if x.Network == "host" || strings.HasPrefix(x.Network, "container:") {
		return nil, core.Invalid("INVALID_ENVIRONMENT", "unsafe network mode")
	}
	material, authErr := d.cliAuthMaterial(ctx, v.TenantID, v.RunID, x)
	if authErr != nil {
		return nil, authErr
	}
	uid, gid := x.UID, x.GID
	if material.Profile != "" {
		uid, gid = CLIProfileIdentity(uid, gid)
	}
	workspace, output, e := d.directories(v, uid, gid)
	if e != nil {
		return nil, unavailable()
	}
	mounts := []map[string]any{{"Type": "bind", "Source": workspace, "Target": "/workspace", "ReadOnly": false}, {"Type": "bind", "Source": output, "Target": "/out", "ReadOnly": false}}
	inputPath, e := d.stageInputs(ctx, v, cfg)
	if e != nil {
		return nil, e
	}
	if inputPath != "" {
		mounts = append(mounts, map[string]any{"Type": "bind", "Source": inputPath, "Target": "/inputs", "ReadOnly": true})
	}
	for target, relative := range x.CLIMounts {
		if !safeRelative(target) || !safeRelative(relative) {
			return nil, core.Invalid("INVALID_CLI_MOUNT", "CLI mount must be relative to managed tenant directory")
		}
		root := filepath.Join(d.root, "cli", scoped(v.TenantID))
		source := filepath.Join(root, relative)
		resolved, e := filepath.EvalSymlinks(source)
		if e != nil || !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
			return nil, core.Invalid("INVALID_CLI_MOUNT", "CLI mount must stay inside managed tenant directory")
		}
		mounts = append(mounts, map[string]any{"Type": "bind", "Source": resolved, "Target": "/cli/" + target, "ReadOnly": true})
	}
	env := []string{"HOME=/tmp", "PYTHONDONTWRITEBYTECODE=1", "PYTHONUNBUFFERED=1"}
	if x.CLIRoot != "" {
		env = append(env, "PATH="+strings.TrimRight(x.CLIRoot, "/")+"/bin:/usr/local/bin:/usr/bin:/bin")
	}
	keys := []string{}
	for key := range x.CLIEnv {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "" || strings.ContainsAny(key, "=\x00") {
			return nil, core.Invalid("INVALID_CLI_ENV", "invalid environment name")
		}
		credential, secretErr := secret.Resolve(ctx, d.secrets, v.TenantID, "cli", x.CLIEnv[key])
		if secretErr != nil {
			return nil, core.Invalid("CLI_SECRET_UNAVAILABLE", "CLI secret environment reference is unset")
		}
		env = append(env, key+"="+credential.Value)
	}
	if material.Profile != "" {
		mounts = append(mounts, map[string]any{"Type": "bind", "Source": material.Profile, "Target": "/cli-auth-profile", "ReadOnly": false})
	}
	env, _ = authEnvironment(env, material, "/cli-auth-profile")
	var args map[string]any
	decoder := json.NewDecoder(strings.NewReader(v.ToolCall.Arguments))
	decoder.UseNumber()
	_ = decoder.Decode(&args)
	payload, _ := json.Marshal(map[string]any{"name": v.ToolCall.Name, "arguments": args, "timeout_seconds": x.TimeoutSeconds})
	network := x.Network
	if network == "" {
		network = "none"
	}
	definition := map[string]any{"Image": x.Image, "User": fmt.Sprintf("%d:%d", uid, gid), "Entrypoint": []string{"python3", "-c", helper}, "Cmd": []string{string(payload)}, "WorkingDir": "/workspace", "Env": env, "Labels": TaskLabels(v, cfg), "AttachStdout": true, "AttachStderr": true, "Tty": false, "StopTimeout": 2, "HostConfig": map[string]any{"ReadonlyRootfs": true, "Privileged": false, "CapDrop": []string{"ALL"}, "SecurityOpt": []string{"no-new-privileges:true"}, "Memory": x.MemoryMiB << 20, "MemorySwap": x.MemoryMiB << 20, "NanoCPUs": x.CPUMillis * 1000000, "PidsLimit": x.PIDs, "NetworkMode": network, "Mounts": mounts, "Tmpfs": map[string]string{"/tmp": "rw,noexec,nosuid,size=67108864"}, "RestartPolicy": map[string]string{"Name": "no"}, "LogConfig": map[string]any{"Type": "json-file", "Config": map[string]string{"max-size": "2m", "max-file": "1"}}}}
	return definition, nil
}
func safeRelative(v string) bool {
	if v == "" || filepath.IsAbs(v) || strings.ContainsRune(v, 0) {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(v), "/") {
		if part == ".." || part == "" || part == "." {
			return false
		}
	}
	return true
}
func (d *Docker) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	var result core.ToolResult
	var tracker *workspaceTracker
	c, exists, e := d.inspect(ctx, v, cfg)
	if e != nil {
		return result, e
	}
	if !exists {
		return result, unknown()
	}
	if c.State.Status == "created" {
		if v.StartAuthorized {
			return result, unknown()
		}
		if cfg.Execution != nil {
			if _, authErr := d.cliAuthMaterial(ctx, v.TenantID, v.RunID, cfg.Execution); authErr != nil {
				return core.ToolResult{ExitCode: 1, Error: core.AsError(authErr), Stderr: core.AsError(authErr).Message}, nil
			}
			for _, ref := range cfg.Execution.CLIEnv {
				if _, e := secret.Resolve(ctx, d.secrets, v.TenantID, "cli", ref); e != nil {
					return core.ToolResult{ExitCode: 1, Error: core.Invalid("CLI_SECRET_UNAVAILABLE", "CLI credential was revoked before task start"), Stderr: "CLI credential unavailable; task did not start"}, nil
				}
			}
		}
		workspace := filepath.Join(d.root, "workspaces", scoped(v.TenantID), scoped(v.ConversationID))
		tracker = startWorkspaceTrace(ctx, v, workspace)
		defer tracker.close()
		status, _, e := d.request(ctx, "POST", "/v1.47/containers/"+taskName(v)+"/start", nil)
		if e != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			return result, unknown()
		}
		if status != 204 {
			return result, unknown()
		}
	}
	return d.collect(ctx, v, cfg, tracker)
}
func (d *Docker) collect(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig, tracker *workspaceTracker) (core.ToolResult, error) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		c, exists, e := d.inspect(ctx, v, cfg)
		if e != nil {
			return core.ToolResult{}, e
		}
		if !exists || c.State.Status == "created" {
			return core.ToolResult{}, unknown()
		}
		if !c.State.Running {
			if c.State.Status != "exited" && c.State.Status != "dead" {
				return core.ToolResult{}, unknown()
			}
			status, raw, e := d.request(ctx, "GET", "/v1.47/containers/"+taskName(v)+"/logs?stdout=true&stderr=true", nil)
			if e != nil {
				return core.ToolResult{}, e
			}
			if status != 200 {
				return core.ToolResult{}, unknown()
			}
			stdout, stderr, e := demux(raw)
			if e != nil {
				return core.ToolResult{}, unknown()
			}
			var result core.ToolResult
			if json.Unmarshal(bytes.TrimSpace(stdout), &result) != nil {
				result = core.ToolResult{ExitCode: c.State.ExitCode, Stderr: string(stderr)}
				if result.ExitCode == 0 {
					result.ExitCode = 1
				}
				if c.State.OOMKilled {
					result.Stderr = "execution exceeded memory limit"
				}
			}
			values := []string{}
			for _, item := range c.Config.Env {
				k, value, _ := strings.Cut(item, "=")
				if k != "HOME" && k != "PATH" && !strings.HasPrefix(k, "XDG_") && k != "PYTHONDONTWRITEBYTECODE" && k != "PYTHONUNBUFFERED" && value != "" {
					values = append(values, value)
				}
			}
			for _, mount := range c.Mounts {
				if mount.Destination == "/cli-auth-profile" {
					profileValues, pe := ProfileCredentialValues(mount.Source)
					if pe != nil {
						return core.ToolResult{ExitCode: 1, Error: core.AsError(pe), Stderr: "CLI profile could not be inspected; private output withheld"}, nil
					}
					values = append(values, profileValues...)
				}
			}
			redactLocalResult(&result, values)
			setWorkspaceTrace(ctx, v, &result, tracker, values)
			if e = d.importArtifacts(ctx, v, cfg, &result); e != nil {
				return core.ToolResult{}, e
			}
			return result, nil
		}
		select {
		case <-ctx.Done():
			return core.ToolResult{}, ctx.Err()
		case <-ticker.C:
		}
	}
}
func demux(raw []byte) (stdout, stderr []byte, err error) {
	for len(raw) > 0 {
		if len(raw) < 8 {
			return nil, nil, io.ErrUnexpectedEOF
		}
		n := int(binary.BigEndian.Uint32(raw[4:8]))
		kind := raw[0]
		raw = raw[8:]
		if n > len(raw) || n > 1<<20 {
			return nil, nil, io.ErrUnexpectedEOF
		}
		switch kind {
		case 1:
			stdout = append(stdout, raw[:n]...)
		case 2:
			stderr = append(stderr, raw[:n]...)
		default:
			return nil, nil, errors.New("invalid Docker log frame")
		}
		raw = raw[n:]
	}
	return
}
func (d *Docker) Cancel(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	c, exists, e := d.inspect(ctx, v, cfg)
	if e != nil {
		return core.ToolResult{}, unknown()
	}
	if !exists || c.State.Status == "created" {
		if v.StartAuthorized {
			return core.ToolResult{}, unknown()
		}
		return core.ToolResult{Canceled: true, ExitCode: 130}, nil
	}
	if c.State.Running {
		status, _, e := d.request(ctx, "POST", "/v1.47/containers/"+taskName(v)+"/stop?t=2", nil)
		if e != nil || status != 204 && status != 304 {
			return core.ToolResult{}, unknown()
		}
	}
	result, e := d.collect(ctx, v, cfg, nil)
	if e != nil {
		return result, unknown()
	}
	result.Canceled = true
	return result, nil
}

// RemoveTask is an explicit operator action, never called during shutdown or normal recovery.
func (d *Docker) RemoveTask(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	_, exists, e := d.inspect(ctx, v, cfg)
	if e != nil || !exists {
		return e
	}
	status, _, e := d.request(ctx, "DELETE", "/v1.47/containers/"+taskName(v)+"?force=true", nil)
	if e != nil {
		return e
	}
	if status != 204 && status != 404 {
		return unavailable()
	}
	return nil
}
