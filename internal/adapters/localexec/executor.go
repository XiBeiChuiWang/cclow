package localexec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const maxToolText = 64 << 10

type Executor struct {
	root, cliRoot string
	journal       *Journal
}

var _ domain.Executor = (*Executor)(nil)

func New(root, cliRoot string) *Executor {
	absoluteRoot, _ := filepath.Abs(root)
	if cliRoot != "" {
		cliRoot, _ = filepath.Abs(cliRoot)
	}
	return &Executor{root: absoluteRoot, cliRoot: cliRoot, journal: NewJournal(filepath.Join(absoluteRoot, "local-executions"))}
}

func (e *Executor) Execute(ctx context.Context, in domain.Invocation) domain.ToolResult {
	return e.journal.RunOnce(ctx, in, func() domain.ToolResult { return e.execute(ctx, in) })
}

func (e *Executor) Inspect(ctx context.Context, in domain.Invocation) (domain.ToolResult, bool) {
	return e.journal.Inspect(ctx, in)
}

type arguments struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Path    string   `json:"path"`
	Offset  int64    `json:"offset"`
	Content *string  `json:"content"`
	Name    string   `json:"name"`
	MIME    string   `json:"mime"`
}

func (e *Executor) execute(ctx context.Context, in domain.Invocation) domain.ToolResult {
	var args arguments
	if len(in.Call.Arguments) > 0 {
		if err := json.Unmarshal(in.Call.Arguments, &args); err != nil {
			return failed("tool arguments must be a JSON object")
		}
	}
	kind := in.Call.Definition.Kind
	if kind == "skill" {
		return e.readSkill(in.Resource, args.Path, args.Offset)
	}
	workspace := filepath.Join(e.root, "workspaces", in.Run.Tenant, in.Run.ConversationID)
	if err := os.MkdirAll(workspace, 0700); err != nil {
		return failed("could not prepare conversation workspace")
	}
	if err := e.materializeInputs(ctx, workspace, in.Run, in.InputFiles, true); err != nil {
		return failed("could not materialize conversation input files")
	}
	switch kind {
	case "shell":
		if strings.TrimSpace(args.Command) == "" {
			return failed("command is required")
		}
		return e.run(ctx, in, workspace, "/bin/sh", []string{"-c", args.Command}, nil)
	case "cli":
		var config domain.CLIConfig
		if err := json.Unmarshal(in.Resource.Data, &config); err != nil {
			return failed("invalid CLI configuration")
		}
		entry, err := e.cliEntry(config)
		if err != nil {
			return failed(err.Error())
		}
		if in.CLIArgs != nil {
			args.Args = in.CLIArgs
		}
		if software, _, _ := strings.Cut(config.Entry, "/"); software == agentBrowser {
			return e.runAgentBrowser(ctx, in, workspace, entry, config, args.Args)
		}
		return e.run(ctx, in, workspace, entry, args.Args, nil)
	case "file_read", "file_list", "file_write", "file_publish":
		return e.workspaceFile(ctx, workspace, kind, args, in.Run)
	default:
		return failed("unsupported local tool")
	}
}

// CheckCLI probes an installed executable with no account credentials.
func (e *Executor) CheckCLI(ctx context.Context, cfg domain.CLIConfig) error {
	entry, err := e.cliEntry(cfg)
	if err != nil {
		return err
	}
	args := cfg.VersionArgs
	if len(args) == 0 {
		args = []string{"--version"}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "cclow-cli-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, entry, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + filepath.Dir(entry) + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir, "LANG=C"}
	cmd.WaitDelay = time.Second
	output := &limitedOutput{remaining: 4096}
	cmd.Stdout, cmd.Stderr = output, output
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("%w: version command did not complete successfully", domain.ErrInvalid)
	}
	version := regexp.MustCompile(`(^|[^0-9A-Za-z.+-])v?` + regexp.QuoteMeta(cfg.Version) + `($|[^0-9A-Za-z.+-])`)
	if !version.MatchString(output.String()) {
		return fmt.Errorf("%w: executable did not report declared version %s", domain.ErrInvalid, cfg.Version)
	}
	return nil
}

func (e *Executor) cliEntry(cfg domain.CLIConfig) (string, error) {
	segments := strings.Split(cfg.Entry, "/")
	if e.cliRoot == "" || len(segments) != 4 || !validID(segments[0]) || !validID(cfg.Version) || segments[1] != cfg.Version || segments[2] != "bin" || !validID(segments[3]) {
		return "", fmt.Errorf("%w: CLI entry must be software/version/bin/executable", domain.ErrInvalid)
	}
	root, err := filepath.EvalSymlinks(e.cliRoot)
	if err != nil {
		return "", fmt.Errorf("%w: CLI software root unavailable", domain.ErrInvalid)
	}
	versionDir := filepath.Join(root, segments[0], cfg.Version)
	executable, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(cfg.Entry)))
	if err != nil {
		return "", fmt.Errorf("%w: versioned CLI entry does not exist", domain.ErrInvalid)
	}
	rel, err := filepath.Rel(versionDir, executable)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == "." {
		return "", fmt.Errorf("%w: CLI executable leaves its version directory", domain.ErrInvalid)
	}
	info, err := os.Stat(executable)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return "", fmt.Errorf("%w: CLI entry is not an executable file", domain.ErrInvalid)
	}
	return executable, nil
}

func (e *Executor) run(ctx context.Context, in domain.Invocation, workspace, executable string, args []string, settings map[string]string) domain.ToolResult {
	environment := filepath.Join(e.root, "execution-env", in.Run.Tenant, in.Run.ConversationID)
	if in.CLIInput != nil {
		if in.Call.Definition.Kind != "cli" || !credentialCoversRun(ctx, *in.CLIInput) {
			return failed("此调用的短期凭证无法覆盖执行时间")
		}
		dir, err := os.MkdirTemp(e.root, "managed-cli-")
		if err != nil {
			return failed("could not prepare managed CLI environment")
		}
		defer os.RemoveAll(dir)
		environment = dir
	}
	homeDir := filepath.Join(environment, "home")
	cache := filepath.Join(environment, "cache")
	temp := filepath.Join(environment, "tmp")
	configuration := filepath.Join(environment, "config")
	for _, dir := range []string{homeDir, cache, temp, configuration} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return failed("could not prepare local process environment")
		}
	}
	command := exec.CommandContext(ctx, executable, args...)
	if in.CLIInput != nil {
		command.Stdin = bytes.NewReader(in.CLIInput.Secret)
	}
	command.Dir = workspace
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	command.WaitDelay = time.Second
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/bin:/usr/bin:/bin"
	}
	if in.Call.Definition.Kind == "cli" {
		path = filepath.Dir(executable) + string(os.PathListSeparator) + path
	}
	env := map[string]string{
		"PATH": path, "HOME": homeDir, "XDG_CONFIG_HOME": configuration, "XDG_CACHE_HOME": cache,
		"TMPDIR": temp, "LANG": "C.UTF-8", "AGENT_INPUT_DIR": filepath.Join(workspace, "inputs", in.Run.ID),
	}
	for name, value := range in.Env {
		if _, reserved := env[name]; reserved || strings.ContainsAny(name, "=\x00") || name == "" || name == "PWD" {
			return failed("invalid local credential environment variable")
		}
		env[name] = value
	}
	if in.Call.Definition.Kind == "cli" {
		for name, value := range cliProxyEnvironment() {
			if _, configured := env[name]; !configured {
				env[name] = value
			}
		}
		if in.CLIArgs != nil && in.Env["GH_TOKEN"] != "" {
			// Only managed GitHub.com credentials reach this path. Keep gh
			// from consulting a host Git configuration or OS credential store.
			env["GH_HOST"] = "github.com"
			env["GH_ENTERPRISE_TOKEN"] = "cclow-unsupported-host"
			env["GH_PROMPT_DISABLED"] = "1"
			env["GH_NO_TELEMETRY"] = "1"
			env["GH_NO_UPDATE_NOTIFIER"] = "1"
			env["GIT_CONFIG_NOSYSTEM"] = "1"
			env["GIT_CONFIG_GLOBAL"] = os.DevNull
		}
	}
	maps.Copy(env, settings)
	if in.CLIInput != nil {
		env["XDG_DATA_HOME"] = homeDir
		env["XDG_STATE_HOME"] = homeDir
	}
	for name, value := range env {
		command.Env = append(command.Env, name+"="+value)
	}
	captureLimit := maxToolText + (32 << 10)
	if in.CLIInput != nil {
		captureLimit = maxToolText + len(in.CLIInput.Secret)
	}
	output := &limitedOutput{remaining: captureLimit}
	stderr := output
	if in.CLIFailedWithoutEffect != nil {
		stderr = &limitedOutput{remaining: captureLimit}
	}
	command.Stdout = output
	command.Stderr = stderr
	if err := command.Start(); err != nil {
		if ctx.Err() != nil {
			return failed("local command canceled before start")
		}
		return failed("could not start local command")
	}
	err := command.Wait()
	if in.Call.Definition.Kind == "shell" || in.CLIInput != nil {
		// Stop any remaining child before the workspace or credentials are released.
		cleanupErr := command.Cancel()
		if cleanupErr == nil && ctx.Err() == nil {
			return unknown("Local command exited with active background processes; the process group was stopped")
		}
		if cleanupErr != nil && !errors.Is(cleanupErr, os.ErrProcessDone) {
			return unknown("could not confirm that the Shell process group stopped")
		}
	}
	if ctx.Err() != nil || errors.Is(err, exec.ErrWaitDelay) {
		return unknown("local command result could not be determined after an interruption")
	}
	result := output.String()
	stderrText := stderr.String()
	if in.CLIInput != nil {
		secret := string(in.CLIInput.Secret)
		result = redactCLIOutput(output, secret)
		if stderr != output {
			stderrText = redactCLIOutput(stderr, secret)
		}
	}
	if stderr != output && stderr.Len() != 0 {
		result = strings.Trim(result+"\n"+stderrText, "\n")
	}
	text := redact(result, in.Credential, in.Env)
	if output.truncated || stderr.truncated || len(text) > maxToolText {
		text = text[:min(len(text), maxToolText)] + "\n[output truncated]"
	}
	if err == nil {
		return domain.ToolResult{State: "succeeded", Text: text}
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		text = strings.TrimSpace(fmt.Sprintf("exit code %d\n%s", exit.ExitCode(), text))
		if in.CLIFailedWithoutEffect != nil && !stderr.truncated &&
			in.CLIFailedWithoutEffect(args, exit.ExitCode(), stderr.Bytes()) {
			return failed(text)
		}
		return unknown(text + "\n程序已启动，退出码无法证明外部操作是否已生效。")
	}
	return unknown("local command exited without a verifiable result")
}

// Retain lookahead when the capture fills so a credential starting in the returned
// prefix can be matched even if it ends past that prefix.
func redactCLIOutput(output *limitedOutput, secret string) string {
	text := output.String()
	if !output.truncated {
		return strings.ReplaceAll(text, secret, "[redacted]")
	}
	limit := len(text) - len(secret) + 1
	var result strings.Builder
	for limit > 0 {
		at := strings.Index(text, secret)
		if at < 0 || at >= limit {
			result.WriteString(text[:limit])
			break
		}
		result.WriteString(text[:at])
		result.WriteString("[redacted]")
		end := at + len(secret)
		text, limit = text[end:], limit-end
	}
	return result.String()
}

func credentialCoversRun(ctx context.Context, input domain.CLIInput) bool {
	if len(input.Secret) == 0 || len(input.Secret) > 64<<10 {
		return false
	}
	until, ok := ctx.Deadline()
	if !ok {
		until = time.Now()
	}
	return input.ExpiresAt.After(until.Add(5 * time.Second))
}

type limitedOutput struct {
	bytes.Buffer
	remaining int
	truncated bool
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if n > o.remaining {
		o.truncated = true
		p = p[:o.remaining]
	}
	o.remaining -= len(p)
	_, _ = o.Buffer.Write(p)
	return n, nil
}

// Redact credentials explicitly delivered to a subprocess or protocol adapter.
func Redact(text, credential string, env map[string]string) string {
	return redact(text, credential, env)
}

func redact(text, credential string, env map[string]string) string {
	secrets := []string{credential}
	for _, value := range env {
		secrets = append(secrets, value)
	}
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	pairs := make([]string, 0, len(secrets)*2)
	for _, secret := range secrets {
		if secret != "" {
			pairs = append(pairs, secret, "[redacted]")
		}
	}
	return strings.NewReplacer(pairs...).Replace(text)
}
