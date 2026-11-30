package control

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

type cliInput struct {
	mu       sync.Mutex
	writer   io.WriteCloser
	secrets  []string
	log      func(string)
	pending  []byte
	buffered []byte
	overflow bool
	profile  string
	silent   bool
}

func (i *cliInput) Write(raw []byte) (int, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	n := len(raw)
	if i.silent {
		return n, nil
	}
	i.pending = append(i.pending, raw...)
	for {
		pos := strings.IndexByte(string(i.pending), '\n')
		if pos < 0 {
			break
		}
		line := string(i.pending[:pos+1])
		i.pending = i.pending[pos+1:]
		i.capture(line)
	}
	if len(i.pending) > 16384 {
		i.pending = nil
		i.buffered = nil
		i.overflow = true
	}
	return n, nil
}

// Only an explicit adapter instruction is public before login completes. Generic
// stdout/stderr may contain a token before its credential file exists.
func (i *cliInput) capture(line string) {
	if strings.HasPrefix(line, "CCLOW_AUTH_INSTRUCTION ") {
		var instruction struct {
			URL    string `json:"url"`
			Code   string `json:"code"`
			Prompt string `json:"prompt"`
		}
		decoder := json.NewDecoder(strings.NewReader(strings.TrimPrefix(line, "CCLOW_AUTH_INSTRUCTION ")))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&instruction) == nil {
			u, err := url.Parse(instruction.URL)
			if err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == "" && len(instruction.URL) <= 2048 && len(instruction.Code) <= 256 && !strings.ContainsAny(instruction.Code, "\r\n\x00") {
				i.logSafe("Open " + u.String() + " code " + instruction.Code + "\n")
				return
			}
			if instruction.URL == "" && instruction.Code == "" && instruction.Prompt == "enter_code" {
				i.log("Enter code\n")
				return
			}
		}
	}
	if i.overflow {
		return
	}
	if len(line) > 16384-len(i.buffered) {
		i.overflow = true
		i.buffered = nil
		return
	}
	i.buffered = append(i.buffered, []byte(line)...)
}

// Inspect before every persistence boundary, including the unterminated final
// line. A profile that cannot be inspected must never enable raw output logging.
func (i *cliInput) logSafe(line string) {
	values, err := environment.ProfileCredentialValues(i.profile)
	if err != nil {
		i.log("[login output withheld: profile could not be inspected]\n")
		return
	}
	for _, value := range append(values, i.secrets...) {
		if value != "" {
			line = strings.ReplaceAll(line, value, "[REDACTED]")
		}
	}
	i.log(line)
}
func (i *cliInput) close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.writer != nil {
		i.writer.Close()
		i.writer = nil
	}
	if !i.silent {
		if len(i.pending) > 0 {
			i.capture(string(i.pending))
		}
		if i.overflow {
			i.log("[oversized login output withheld]\n")
		} else if len(i.buffered) > 0 {
			i.logSafe(string(i.buffered))
		}
	}
	i.buffered = nil
	i.pending = nil
}
func (m *Manager) CLIAuthInput(ctx context.Context, p core.Principal, id, input string) error {
	if !p.IsAdmin() {
		return core.Forbidden()
	}
	if len(input) == 0 || len(input) > 8192 || strings.ContainsRune(input, 0) {
		return core.Invalid("INVALID_CLI_INPUT", "input must contain 1 to 8192 bytes")
	}
	c, _, e := m.Store.GetCLIConnection(ctx, p.TenantID, id)
	if e != nil {
		return e
	}
	if e = ownCLIConnection(p, c); e != nil {
		return e
	}
	v, ok := m.authInputs.Load(p.TenantID + "\x00" + id)
	if !ok {
		return core.Conflict("CLI_INPUT_UNAVAILABLE", "no interactive login is running on this host")
	}
	i := v.(*cliInput)
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.writer == nil {
		return core.Conflict("CLI_INPUT_UNAVAILABLE", "login input has closed")
	}
	i.secrets = append(i.secrets, input)
	i.silent = true
	i.pending = nil
	i.buffered = nil
	if file, ok := i.writer.(*os.File); ok {
		if e := file.SetWriteDeadline(time.Now().Add(2 * time.Second)); e != nil {
			return core.Conflict("CLI_INPUT_UNAVAILABLE", "interactive input deadline unavailable")
		}
		defer file.SetWriteDeadline(time.Time{})
	}
	_, e = io.WriteString(i.writer, input+"\n")
	return e
}
func (m *Manager) RegisterCLIAuthHandlers(w *ManagementWorker) {
	for _, kind := range []string{"cli_login", "cli_status", "cli_logout"} {
		w.Handle(kind, m.runCLIAuthJob)
	}
}
func (m *Manager) CreateCLIAuthJob(ctx context.Context, p core.Principal, id, action, key string) (core.ManagementJob, bool, error) {
	if !p.IsAdmin() {
		return core.ManagementJob{}, false, core.Forbidden()
	}
	if action != "login" && action != "status" && action != "logout" {
		return core.ManagementJob{}, false, core.Invalid("INVALID_CLI_ACTION", "action must be login, status or logout")
	}
	c, _, e := m.Store.GetCLIConnection(ctx, p.TenantID, id)
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	if e = ownCLIConnection(p, c); e != nil {
		return core.ManagementJob{}, false, e
	}
	provider, e := m.Store.GetCLIAuthProvider(ctx, p.TenantID, c.ProviderID)
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	if provider.Kind != "cli_profile" && action == "login" {
		return core.ManagementJob{}, false, core.Invalid("CLI_AUTH_UNSUPPORTED", "use static credentials or a browser authorization session for this provider")
	}
	raw, _ := json.Marshal(map[string]string{"connection_id": id, "action": action})
	return m.CreateManagementJob(ctx, p, "cli_"+action, id, raw, key)
}
func (m *Manager) profileCommand(ctx context.Context, tenant string, p core.CLIAuthProvider, profile string, argv []string) (*exec.Cmd, error) {
	cfg, e := m.Snapshot(ctx)
	if e != nil {
		return nil, e
	}
	var selected *core.ExecutionConfig
	var t config.Tenant
	for _, candidate := range cfg.Tenants {
		if candidate.ID == tenant {
			t = candidate
		}
	}
	for _, candidate := range t.Environments {
		if candidate.ID == p.EnvironmentID {
			x := candidate.ExecutionConfig
			selected = &x
		}
	}
	if p.EnvironmentID == "" {
		selected = t.Execution
		if selected == nil {
			x := core.ExecutionConfig{Driver: "local"}
			selected = &x
		}
	}
	if selected == nil {
		return nil, core.Invalid("INVALID_CLI_ENVIRONMENT", "authorization environment does not exist")
	}
	driver := core.ExecutionDriver(selected)
	if !slices.Contains(cfg.Environment.EnabledDrivers, driver) {
		return nil, core.Invalid("EXECUTION_DRIVER_DISABLED", "authorization execution driver is disabled")
	}
	home := profile
	env := []string{"PATH=/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin", "HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_CACHE_HOME=" + filepath.Join(home, ".cache"), "XDG_DATA_HOME=" + filepath.Join(home, ".local", "share")}
	if p.ProfileEnv != "" {
		env = append(env, p.ProfileEnv+"="+home)
	}
	for _, dir := range []string{profile, filepath.Join(profile, ".config"), filepath.Join(profile, ".cache"), filepath.Join(profile, ".local", "share")} {
		if e = os.MkdirAll(dir, 0700); e != nil {
			return nil, e
		}
	}
	if driver == "local" {
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Env = env
		cmd.Dir = profile
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error {
			if cmd.Process == nil {
				return os.ErrProcessDone
			}
			err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			if err == syscall.ESRCH {
				return os.ErrProcessDone
			}
			return err
		}
		cmd.WaitDelay = 2 * time.Second
		return cmd, nil
	}
	if selected.Image == "" || !strings.Contains(selected.Image, "@sha256:") {
		return nil, core.Invalid("INVALID_CLI_ENVIRONMENT", "Docker authorization requires a pinned image")
	}
	docker, e := exec.LookPath("docker")
	if e != nil {
		return nil, core.Invalid("CLI_AUTH_UNSUPPORTED", "Docker CLI is unavailable for profile login")
	}
	network := selected.Network
	if network == "" {
		network = "none"
	}
	if network == "host" || strings.HasPrefix(network, "container:") {
		return nil, core.Invalid("INVALID_CLI_ENVIRONMENT", "unsafe Docker network")
	}
	uid, gid := environment.CLIProfileIdentity(selected.UID, selected.GID)
	containerName := "cclow-auth-" + core.NewID("profile")
	args := []string{"--host", "unix://" + cfg.Environment.DockerSocket, "run", "--name", containerName, "--rm", "-i", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--network", network, "--user", fmt.Sprintf("%d:%d", uid, gid), "--tmpfs", "/tmp:rw,nosuid,size=67108864", "--mount", "type=bind,source=" + profile + ",target=/profile", "--env", "HOME=/profile", "--env", "XDG_CONFIG_HOME=/profile/.config", "--env", "XDG_CACHE_HOME=/profile/.cache", "--env", "XDG_DATA_HOME=/profile/.local/share"}
	if p.ProfileEnv != "" {
		args = append(args, "--env", p.ProfileEnv+"=/profile")
	}
	root, e := m.DataRoot()
	if e != nil {
		return nil, e
	}
	sum := sha256.Sum256([]byte(tenant))
	base := filepath.Join(root, "cli", fmt.Sprintf("%x", sum[:]))
	seen := map[string]bool{}
	for _, b := range t.CLIBindings {
		if b.EnvironmentID != p.EnvironmentID {
			continue
		}
		for target, relative := range b.Mounts {
			if seen[target] {
				continue
			}
			seen[target] = true
			source := filepath.Join(base, relative)
			resolved, e := filepath.EvalSymlinks(source)
			if e != nil || !strings.HasPrefix(resolved, base+string(os.PathSeparator)) || strings.ContainsAny(target+source, ",\x00\n") || strings.Contains(target, "..") {
				return nil, core.Invalid("INVALID_CLI_MOUNT", "invalid managed installation mount")
			}
			args = append(args, "--mount", "type=bind,source="+resolved+",target=/cli/"+target+",readonly")
		}
	}
	if os.Geteuid() == 0 && (uid > 0 || gid > 0) {
		for _, dir := range []string{profile, filepath.Join(profile, ".config"), filepath.Join(profile, ".cache"), filepath.Join(profile, ".local"), filepath.Join(profile, ".local", "share")} {
			if e = os.Chown(dir, uid, gid); e != nil {
				return nil, core.Invalid("CLI_PROFILE_PERMISSIONS", "could not assign profile ownership to Docker execution identity")
			}
		}
	}
	args = append(args, "--entrypoint", argv[0], selected.Image)
	args = append(args, argv[1:]...)
	cmd := exec.CommandContext(ctx, docker, args...)
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stop := exec.CommandContext(cleanup, docker, "--host", "unix://"+cfg.Environment.DockerSocket, "rm", "-f", containerName)
		stop.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin", "HOME=" + profile}
		_ = stop.Run()
		return nil
	}
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin:/opt/homebrew/bin", "HOME=" + profile}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}
func (m *Manager) runCLIAuthJob(ctx context.Context, j core.ManagementJob, log func(string)) (result map[string]any, e error) {
	var request struct {
		ID     string `json:"connection_id"`
		Action string `json:"action"`
	}
	if json.Unmarshal(j.Request, &request) != nil {
		return nil, core.Invalid("INVALID_CLI_AUTH_JOB", "invalid authorization job")
	}
	e = m.Store.WithCLIProfileLock(ctx, j.TenantID, request.ID, func() error {
		c, _, e := m.Store.GetCLIConnection(ctx, j.TenantID, request.ID)
		if e != nil {
			return e
		}
		p, e := m.Store.GetCLIAuthProvider(ctx, j.TenantID, c.ProviderID)
		if e != nil {
			return e
		}
		admin := core.Principal{TenantID: j.TenantID, SubjectType: "admin"}
		if p.Kind != "cli_profile" {
			if request.Action == "logout" {
				c, e = m.RevokeCLIConnection(ctx, admin, c.ID)
			}
			result = map[string]any{"connection": c}
			return e
		}
		if request.Action == "login" {
			c, e = m.Store.UpdateCLIConnection(ctx, j.TenantID, c.ID, func(c *core.CLIConnection, cipher []byte) ([]byte, error) {
				private, e := m.openCLI(*c, cipher)
				if e != nil {
					return nil, e
				}
				c.Status = "pending"
				c.Version++
				return m.sealCLI(*c, private)
			})
			if e != nil {
				return e
			}
		}
		version := c.Version
		profile, e := m.profilePath(j.TenantID, c.ID)
		if e != nil {
			return e
		}
		argv := p.StatusCommand
		if request.Action == "login" {
			argv = p.LoginCommand
		}
		if request.Action == "logout" {
			argv = p.LogoutCommand
		}
		cmd, e := m.profileCommand(ctx, j.TenantID, p, profile, argv)
		if e != nil {
			return e
		}
		input := &cliInput{log: log, profile: profile, silent: request.Action != "login"}
		input.writer, e = cmd.StdinPipe()
		if e != nil {
			return e
		}
		cmd.Stdout = input
		cmd.Stderr = input
		if request.Action == "login" {
			m.authInputs.Store(j.TenantID+"\x00"+c.ID, input)
			defer m.authInputs.Delete(j.TenantID + "\x00" + c.ID)
		}
		defer input.close()
		runErr := cmd.Run()
		if runErr == nil && request.Action == "login" {
			check, e := m.profileCommand(ctx, j.TenantID, p, profile, p.StatusCommand)
			if e != nil {
				return e
			}
			check.Stdout = io.Discard
			check.Stderr = io.Discard
			runErr = check.Run()
		}
		if runErr != nil {
			input.mu.Lock()
			input.silent = true
			input.mu.Unlock()
		}
		if request.Action == "logout" {
			_, e = m.RevokeCLIConnection(ctx, admin, c.ID)
			if e != nil {
				return e
			}
		} else {
			e = m.Store.WithManagementPublication(ctx, j, func() error {
				c, e = m.Store.UpdateCLIConnection(ctx, j.TenantID, c.ID, func(c *core.CLIConnection, cipher []byte) ([]byte, error) {
					if c.Version != version || c.Status == "revoked" {
						return nil, core.Conflict("CLI_AUTH_CHANGED", "authorization was revoked or changed while command ran")
					}
					if runErr == nil {
						c.Status = "active"
					} else {
						c.Status = "pending"
					}
					return cipher, nil
				})
				return e
			})
			if e != nil {
				return e
			}
		}
		if runErr != nil {
			return core.Invalid("CLI_AUTH_COMMAND_FAILED", "CLI authorization command failed; inspect bounded management logs (desktop-only or TTY-only login is unsupported)")
		}
		result = map[string]any{"connection": c}
		return nil
	})
	return
}
