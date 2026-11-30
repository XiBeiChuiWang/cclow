package environment

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CLIInstallSpec contains administrator-supplied installation instructions.
type CLIInstallSpec struct {
	Kind, Package, Version, Executable string
	Command                            []string
}
type CLIInstallResult struct{ Executable, Version string }

func installArgv(root string, s CLIInstallSpec) ([][]string, error) {
	switch s.Kind {
	case "npm":
		pkg := s.Package
		if s.Version != "" {
			pkg += "@" + s.Version
		}
		if pkg == "" || strings.HasPrefix(pkg, "-") {
			return nil, fmt.Errorf("package required")
		}
		return [][]string{{"npm", "install", "--prefix", root, "--no-audit", "--no-fund", "--", pkg}}, nil
	case "pip":
		pkg := s.Package
		if s.Version != "" {
			pkg += "==" + s.Version
		}
		if pkg == "" || strings.HasPrefix(pkg, "-") {
			return nil, fmt.Errorf("package required")
		}
		return [][]string{{"python3", "-m", "venv", root}, {filepath.Join(root, "bin", "python"), "-m", "pip", "install", "--disable-pip-version-check", "--", pkg}}, nil
	case "command":
		if len(s.Command) == 0 || s.Command[0] == "" {
			return nil, fmt.Errorf("install command required")
		}
		return [][]string{s.Command}, nil
	}
	return nil, fmt.Errorf("unsupported installer")
}

// InstallCLI installs exclusively within a new managed version directory. The
// caller publishes a configuration binding only after this method verifies it.
func InstallCLI(ctx context.Context, root, mountID string, s CLIInstallSpec, x core.ExecutionConfig, o Options, log func(string)) (CLIInstallResult, error) {
	var result CLIInstallResult
	if !safeRelative(s.Executable) {
		return result, core.Invalid("INVALID_EXECUTABLE", "executable must be relative to installation directory")
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		return result, e
	}
	root, e := filepath.EvalSymlinks(root)
	if e != nil {
		return result, e
	}
	home := filepath.Join(root, ".home")
	if e := os.MkdirAll(home, 0700); e != nil {
		return result, e
	}
	runtimeRoot := root
	if core.ExecutionDriver(&x) == "docker" {
		runtimeRoot = "/cli/" + mountID
	}
	commands, e := installArgv(runtimeRoot, s)
	if e != nil {
		return result, core.Invalid("INVALID_INSTALLATION", e.Error())
	}
	env := []string{"PATH=/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin", "HOME=" + filepath.Join(runtimeRoot, ".home"), "TMPDIR=" + filepath.Join(runtimeRoot, ".home"), "LANG=C.UTF-8", "PIP_CONFIG_FILE=/dev/null", "NPM_CONFIG_USERCONFIG=/dev/null", "PYTHONNOUSERSITE=1"}
	run := func(runCtx context.Context, argv []string) (string, error) {
		if core.ExecutionDriver(&x) == "docker" {
			return runManagementDocker(runCtx, root, runtimeRoot, x, o, argv, env, log)
		}
		cmd := localCommand(runCtx, argv, root, env)
		output := &managementOutput{log: log}
		cmd.Stdout = output
		cmd.Stderr = output
		if e := cmd.Run(); e != nil {
			return "", core.Invalid("CLI_INSTALL_COMMAND_FAILED", "installation command failed; check runtime and package availability")
		}
		return output.String(), nil
	}
	for _, argv := range commands {
		if _, e = run(ctx, argv); e != nil {
			return result, e
		}
	}
	candidate := filepath.Join(root, s.Executable)
	resolved, e := filepath.EvalSymlinks(candidate)
	if e != nil || !strings.HasPrefix(resolved, root+string(os.PathSeparator)) {
		return result, core.Invalid("INVALID_EXECUTABLE", "installed executable is missing or leaves its version directory")
	}
	info, e := os.Stat(resolved)
	if e != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return result, core.Invalid("INVALID_EXECUTABLE", "installed command must be an executable file")
	}
	executable := filepath.Join(runtimeRoot, s.Executable)
	if core.ExecutionDriver(&x) == "docker" {
		if e = os.Chmod(root, 0755); e != nil {
			return result, e
		}
	}
	probeCtx, probeCancel := context.WithTimeout(ctx, 5*time.Second)
	defer probeCancel()
	version, e := run(probeCtx, []string{executable, "--version"})
	if e != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		version = ""
		if log != nil {
			log("\nVersion probe unavailable; executable file verified.\n")
		}
	}
	result = CLIInstallResult{Executable: executable, Version: strings.TrimSpace(version)}
	return result, nil
}

type managementOutput struct {
	mu   sync.Mutex
	data []byte
	log  func(string)
}

func (w *managementOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := (64 << 10) - len(w.data); room > 0 {
		part := p[:min(len(p), room)]
		w.data = append(w.data, part...)
		if w.log != nil {
			w.log(string(part))
		}
	}
	return len(p), nil
}
func (w *managementOutput) String() string { w.mu.Lock(); defer w.mu.Unlock(); return string(w.data) }
func runManagementDocker(ctx context.Context, root, target string, x core.ExecutionConfig, o Options, argv, env []string, log func(string)) (string, error) {
	return runConfiguredDocker(ctx, root, target, x, o, argv, env, log, false)
}
func runConfiguredDocker(ctx context.Context, root, target string, x core.ExecutionConfig, o Options, argv, env []string, log func(string), probe bool) (string, error) {
	d, e := NewDocker(o)
	if e != nil {
		return "", e
	}
	// Install in a dedicated container and persistent mount, never in an Agent task.
	def := map[string]any{"Image": x.Image, "Entrypoint": argv, "Cmd": []string{}, "Env": env, "WorkingDir": target, "AttachStdout": true, "AttachStderr": true, "Tty": false, "HostConfig": map[string]any{"ReadonlyRootfs": true, "NetworkMode": "bridge", "CapDrop": []string{"ALL"}, "SecurityOpt": []string{"no-new-privileges:true"}, "Memory": int64(512 << 20), "PidsLimit": int64(256), "Mounts": []map[string]any{{"Type": "bind", "Source": root, "Target": target, "ReadOnly": false}}, "Tmpfs": map[string]string{"/tmp": "rw,nosuid,size=268435456"}, "RestartPolicy": map[string]string{"Name": "no"}}}
	if x.Network != "" && x.Network != "none" {
		def["HostConfig"].(map[string]any)["NetworkMode"] = x.Network
	}
	if probe {
		mounts, err := cliProbeMounts(x, o)
		if err != nil {
			return "", err
		}
		host := def["HostConfig"].(map[string]any)
		host["NetworkMode"] = "none"
		host["Mounts"] = mounts
		host["PidsLimit"] = int64(64)
		host["Memory"] = int64(256 << 20)
		def["User"] = fmt.Sprintf("%d:%d", x.UID, x.GID)
	}
	status, raw, e := d.request(ctx, "POST", "/v1.47/containers/create", def)
	if e != nil {
		return "", e
	}
	var created struct {
		ID string `json:"Id"`
	}
	if status != 201 || json.Unmarshal(raw, &created) != nil || created.ID == "" {
		return "", core.Invalid("CLI_INSTALL_CONTAINER_FAILED", "cannot create install container; image must provide installer runtime")
	}
	path := "/v1.47/containers/" + url.PathEscape(created.ID)
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _, _ = d.request(cleanup, "DELETE", path+"?force=1", nil)
	}()
	status, _, e = d.request(ctx, "POST", path+"/start", nil)
	if e != nil || status != 204 {
		return "", core.Invalid("CLI_INSTALL_CONTAINER_FAILED", "cannot start installer; selected image must provide installer runtime")
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		status, raw, e = d.request(ctx, "GET", path+"/json", nil)
		if e != nil {
			return "", e
		}
		var state containerInfo
		if status != 200 || json.Unmarshal(raw, &state) != nil {
			return "", unavailable()
		}
		if !state.State.Running {
			var logs []byte
			var e error
			if probe {
				logs, e = readDockerLogBytes(ctx, d, path+"/logs?stdout=1&stderr=1", (256<<10)*9+1)
			} else {
				logs, e = readManagementDockerLogs(ctx, d, path+"/logs?stdout=1&stderr=1")
			}
			if e != nil {
				return "", e
			}
			output := dockerManagementLogs(logs)
			if probe {
				if len(logs) > (256<<10)*9 {
					return "", core.Invalid("CLI_PROBE_FAILED", "CLI inventory transport limit exceeded")
				}
				output = dockerManagementLogsLimit(logs, (256<<10)+1)
			}
			if log != nil {
				log(output)
			}
			if state.State.ExitCode != 0 {
				return "", core.Invalid("CLI_INSTALL_COMMAND_FAILED", "container installer failed; check package and runtime availability")
			}
			return output, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
		}
	}
}
func dockerManagementLogs(raw []byte) string { return dockerManagementLogsLimit(raw, 64<<10) }
func dockerManagementLogsLimit(raw []byte, limit int) string {
	var out strings.Builder
	for len(raw) >= 8 && (raw[0] == 1 || raw[0] == 2) && raw[1] == 0 && raw[2] == 0 && raw[3] == 0 {
		n := int(binary.BigEndian.Uint32(raw[4:8]))
		raw = raw[8:]
		if n > len(raw) {
			break
		}
		_, _ = io.WriteString(&out, string(raw[:n]))
		raw = raw[n:]
	}
	if out.Len() == 0 {
		return string(raw[:min(len(raw), limit)])
	}
	s := out.String()
	return s[:min(len(s), limit)]
}

func readManagementDockerLogs(ctx context.Context, d *Docker, path string) ([]byte, error) {
	return readDockerLogBytes(ctx, d, path, 64<<10)
}
func readDockerLogBytes(ctx context.Context, d *Docker, path string, limit int64) ([]byte, error) {
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, e := http.NewRequestWithContext(call, http.MethodGet, d.base+path, nil)
	if e != nil {
		return nil, e
	}
	response, e := d.client.Do(request)
	if e != nil {
		return nil, unavailable()
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, unavailable()
	}
	return io.ReadAll(io.LimitReader(response.Body, limit))
}
