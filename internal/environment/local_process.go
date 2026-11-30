//go:build linux || darwin

package environment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

const localVisible = 16384
const localMaxFile = 20 << 20

type localOutput struct {
	data  []byte
	total int64
	limit int
}

func (w *localOutput) Write(p []byte) (int, error) {
	w.total += int64(len(p))
	if left := w.limit - len(w.data); left > 0 {
		w.data = append(w.data, p[:min(left, len(p))]...)
	}
	return len(p), nil
}
func localCommand(ctx context.Context, command []string, workspace string, env []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = workspace
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		e := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if e == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return e
	}
	cmd.WaitDelay = time.Second
	return cmd
}

// localCLIPath makes single-executable bindings usable by scripts through
// their logical names. The task's aliases point to the pinned software paths.
func localCLIPath(output string, env []string, commands []core.CLICommand) ([]string, error) {
	aliases := map[string]string{}
	for _, command := range commands {
		if command.DependencyError != "" || len(command.Command) != 1 || !filepath.IsAbs(command.Command[0]) {
			continue
		}
		name := command.Name
		if name == "" {
			name = command.ID
		}
		if !safeRelative(name) || filepath.Base(name) != name {
			continue
		}
		if previous := aliases[name]; previous != "" && previous != command.Command[0] {
			return nil, core.Conflict("CLI_DEPENDENCY_AMBIGUOUS", "more than one executable supplies "+name)
		}
		aliases[name] = command.Command[0]
	}
	if len(aliases) == 0 {
		return env, nil
	}
	root, err := os.OpenRoot(output)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	const directory = "cli-bin"
	if err = root.Mkdir(directory, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err := root.Lstat(directory)
	if err != nil || !info.IsDir() {
		return nil, core.Conflict("CLI_PATH_UNAVAILABLE", "task CLI directory is unavailable")
	}
	for name, executable := range aliases {
		path := filepath.Join(directory, name)
		if err = root.Symlink(executable, path); errors.Is(err, os.ErrExist) {
			got, readErr := root.Readlink(path)
			if readErr != nil || got != executable {
				return nil, core.Conflict("CLI_SOFTWARE_CHANGED", "a task CLI entry was changed")
			}
		} else if err != nil {
			return nil, err
		}
	}
	for i, value := range env {
		if path, found := strings.CutPrefix(value, "PATH="); found {
			env[i] = "PATH=" + filepath.Join(output, directory) + string(os.PathListSeparator) + path
			break
		}
	}
	return env, nil
}

func (l *Local) run(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig, env []string, values []string) core.ToolResult {
	workspace, output, _ := l.locations(v)
	r := core.ToolResult{}
	if v.ToolCall.Name != "shell" && v.ToolCall.Name != "process_exec" {
		return l.runFile(ctx, v, cfg, workspace, output)
	}
	var args struct {
		Command json.RawMessage `json:"command"`
		Cwd     string          `json:"cwd"`
		Input   json.RawMessage `json:"input"`
	}
	_ = json.Unmarshal([]byte(v.ToolCall.Arguments), &args)
	command := []string{}
	if v.ToolCall.Name == "shell" {
		var s string
		_ = json.Unmarshal(args.Command, &s)
		command = []string{"/bin/sh", "-c", s}
	} else {
		_ = json.Unmarshal(args.Command, &command)
	}
	if args.Cwd != "" && args.Cwd != "." {
		if !safeRelative(args.Cwd) {
			r.ExitCode = 1
			r.Stderr = "cwd must stay in workspace"
			return r
		}
		candidate := filepath.Join(workspace, args.Cwd)
		resolved, e := filepath.EvalSymlinks(candidate)
		if e != nil || resolved != candidate {
			r.ExitCode = 1
			r.Stderr = "cwd must be an existing workspace directory without symlinks"
			return r
		}
		info, e := os.Stat(candidate)
		if e != nil || !info.IsDir() {
			r.ExitCode = 1
			r.Stderr = "cwd must be a directory"
			return r
		}
		workspace = candidate
	}
	env, err := localCLIPath(output, env, cfg.CLICommands)
	if err != nil {
		return core.ToolResult{ExitCode: 1, Error: core.AsError(err), Stderr: "could not prepare the task CLI commands"}
	}
	cmd := localCommand(ctx, command, workspace, env)
	extra := 0
	for _, value := range values {
		extra = max(extra, len(value))
	}
	out, errOut := &localOutput{limit: localMaxFile + extra}, &localOutput{limit: localMaxFile + extra}
	cmd.Stdout = out
	cmd.Stderr = errOut
	if v.ToolCall.Name == "process_exec" {
		cmd.Stdin = bytes.NewReader(append(args.Input, '\n'))
	}
	e := cmd.Run()
	r.TotalBytes = out.total + errOut.total
	r.Truncated = out.total > localVisible || errOut.total > localVisible
	visibleOut := []byte(localRedact(string(out.data), values))
	visibleErr := []byte(localRedact(string(errOut.data), values))
	r.Stdout = string(visibleOut[:min(localVisible, len(visibleOut))])
	r.Stderr = string(visibleErr[:min(localVisible, len(visibleErr))])
	if e != nil {
		r.ExitCode = 1
		var exit *exec.ExitError
		if errors.As(e, &exit) {
			r.ExitCode = exit.ExitCode()
		}
		if r.ExitCode < 0 {
			r.ExitCode = 1
		}
		if r.Stderr == "" {
			r.Stderr = "local process failed to start or complete"
		}
	}
	if ctx.Err() != nil {
		r.TimedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
		r.Canceled = !r.TimedOut
		r.ExitCode = 130
		if r.TimedOut {
			r.ExitCode = 124
		}
	}
	// Redact before logs reach durable storage.
	for name, raw := range map[string][]byte{"stdout": out.data, "stderr": errOut.data} {
		clean := []byte(localRedact(string(raw), values))
		if e := os.WriteFile(filepath.Join(output, name), clean[:min(localMaxFile, len(clean))], 0600); e != nil {
			r.Error = core.Invalid("LOCAL_OUTPUT_UNAVAILABLE", "process completed but logs could not be saved")
		}
	}
	if v.ToolCall.Name == "process_exec" && r.ExitCode == 0 {
		if out.total > 65536 {
			r.Error = core.Invalid("PROCESS_OUTPUT_TOO_LARGE", "process completed; JSON output exceeds 64 KiB; it was not retried")
		} else if !json.Valid(bytes.TrimSpace(out.data)) {
			r.Error = core.Invalid("PROCESS_OUTPUT_INVALID", "process completed; stdout is not valid JSON; it was not retried")
		} else {
			r.Data = append(json.RawMessage(nil), bytes.TrimSpace(out.data)...)
		}
		if r.Error != nil {
			r.ExitCode = 1
		}
	}
	return r
}

var _ io.Writer = (*localOutput)(nil)
