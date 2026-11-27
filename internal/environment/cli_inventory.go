package environment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/cliversion"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

func cliNameValid(s string) bool {
	if len(s) == 0 || len(s) > 96 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return s[0] != '-'
}
func cliStatus(command core.CLICommand) core.CLIToolStatus {
	name := command.Name
	if name == "" {
		name = command.ID
	}
	return core.CLIToolStatus{ID: command.ID, Name: name, Command: command.Command, FromRoot: command.FromRoot, Status: "unchecked", CheckedAt: time.Now().UTC()}
}
func cliFailure(s core.CLIToolStatus, status, code string) core.CLIToolStatus {
	s.Status = status
	s.ErrorCode = code
	return s
}
func insideCLI(root, candidate string) bool {
	r, e := filepath.Rel(root, candidate)
	return e == nil && r != "." && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}
func cliIdentity(x core.ExecutionConfig, c core.CLICommand) core.CLIToolStatus {
	s := cliStatus(c)
	if c.DependencyError != "" {
		return cliFailure(s, "unavailable", c.DependencyError)
	}
	if len(c.Command) == 0 {
		return cliFailure(s, "invalid_path", "CLI_INVALID_EXECUTABLE")
	}
	executable := c.Command[0]
	if !filepath.IsAbs(executable) {
		if strings.ContainsAny(executable, "/\\") {
			return cliFailure(s, "invalid_path", "CLI_INVALID_EXECUTABLE")
		}
		executable = ""
		search := os.Getenv("PATH")
		if x.CLIRoot != "" {
			search = filepath.Join(x.CLIRoot, "bin") + string(os.PathListSeparator) + search
		}
		for _, dir := range filepath.SplitList(search) {
			if !filepath.IsAbs(dir) {
				continue
			}
			candidate := filepath.Join(dir, c.Command[0])
			info, err := os.Stat(candidate)
			if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
				executable = candidate
				break
			}
		}
		if executable == "" {
			return cliFailure(s, "not_installed", "CLI_DEPENDENCY_MISSING")
		}
	}
	resolved, e := filepath.EvalSymlinks(executable)
	if e != nil {
		if os.IsNotExist(e) {
			return cliFailure(s, "not_installed", "CLI_DEPENDENCY_MISSING")
		}
		return cliFailure(s, "invalid_path", "CLI_INVALID_EXECUTABLE")
	}
	if c.FromRoot {
		root, e := filepath.EvalSymlinks(x.CLIRoot)
		if e != nil || !insideCLI(root, resolved) {
			return cliFailure(s, "invalid_path", "CLI_PATH_ESCAPE")
		}
	}
	info, e := os.Stat(resolved)
	if e != nil {
		return cliFailure(s, "not_installed", "CLI_DEPENDENCY_MISSING")
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return cliFailure(s, "not_executable", "CLI_NOT_EXECUTABLE")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d\x00%d\x00%s", resolved, info.Size(), info.ModTime().UnixNano(), info.Mode().Perm(), cliObjectIdentity(info))))
	s.ResolvedPath = resolved
	s.Fingerprint = hex.EncodeToString(sum[:])
	s.Status = "available"
	if c.Fingerprint != "" && c.Fingerprint != s.Fingerprint {
		return cliFailure(s, "changed", "CLI_SOFTWARE_CHANGED")
	}
	return s
}
func PinLocalCLI(x core.ExecutionConfig, c core.CLICommand) core.CLICommand {
	s := cliIdentity(x, c)
	if s.Status != "available" {
		c.DependencyError = s.ErrorCode
		return c
	}
	c.Command = append([]string{s.ResolvedPath}, c.Command[1:]...)
	c.Fingerprint = s.Fingerprint
	return c
}
func localCLITargets(x core.ExecutionConfig, targets []core.CLICommand) ([]core.CLICommand, error) {
	out := append([]core.CLICommand{}, targets...)
	if len(out) > 128 {
		return nil, core.Invalid("CLI_INVENTORY_LIMIT", "at most 128 explicit CLI entries may be inspected")
	}
	if x.CLIRoot == "" {
		return out, nil
	}
	root, e := filepath.EvalSymlinks(x.CLIRoot)
	if e != nil {
		if os.IsNotExist(e) {
			return out, nil
		}
		return nil, core.Invalid("CLI_DIRECTORY_UNAVAILABLE", "cannot inspect software directory")
	}
	bin := filepath.Join(root, "bin")
	resolved, e := filepath.EvalSymlinks(bin)
	if e != nil {
		if os.IsNotExist(e) {
			return out, nil
		}
		return nil, core.Invalid("CLI_DIRECTORY_UNAVAILABLE", "cannot inspect software entry directory")
	}
	if !insideCLI(root, resolved) {
		return nil, core.Invalid("CLI_PATH_ESCAPE", "bin directory leaves the software root")
	}
	f, e := os.Open(resolved)
	if e != nil {
		return nil, core.Invalid("CLI_DIRECTORY_UNAVAILABLE", "software entry directory is unreadable")
	}
	defer f.Close()
	entries, e := f.ReadDir(129)
	if e != nil && e != io.EOF {
		return nil, core.Invalid("CLI_DIRECTORY_UNAVAILABLE", "cannot list software entry directory")
	}
	if len(entries) > 128 {
		return nil, core.Invalid("CLI_INVENTORY_LIMIT", "software bin directory exceeds 128 entries")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		name := entry.Name()
		if !cliNameValid(name) || entry.IsDir() {
			continue
		}
		p := filepath.Join(x.CLIRoot, "bin", name)
		found := false
		for _, c := range out {
			if c.ID == name || c.Name == name || len(c.Command) > 0 && c.Command[0] == p {
				found = true
				break
			}
		}
		if !found {
			out = append(out, core.CLICommand{ID: name, Name: name, Command: []string{p}, FromRoot: true})
		}
	}
	return out, nil
}
func ProbeCLIs(ctx context.Context, x core.ExecutionConfig, targets []core.CLICommand, o Options) ([]core.CLIToolStatus, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if core.ExecutionDriver(&x) == "docker" {
		return probeDockerCLIs(ctx, x, targets, o, true)
	}
	commands, e := localCLITargets(x, targets)
	if e != nil {
		return nil, e
	}
	results := make([]core.CLIToolStatus, len(commands))
	sem := make(chan struct{}, 4)
	var group sync.WaitGroup
	for i, c := range commands {
		if ctx.Err() != nil {
			break
		}
		group.Add(1)
		go func(i int, c core.CLICommand) {
			defer group.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			results[i] = probeLocalCLI(ctx, x, c)
		}(i, c)
	}
	group.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return results, nil
}
func probeLocalCLI(ctx context.Context, x core.ExecutionConfig, c core.CLICommand) core.CLIToolStatus {
	s := cliIdentity(x, c)
	if s.Status != "available" {
		return s
	}
	home, e := os.MkdirTemp("", "cclow-cli-probe-")
	if e != nil {
		return cliFailure(s, "check_failed", "CLI_PROBE_FAILED")
	}
	defer os.RemoveAll(home)
	argv := append([]string{s.ResolvedPath}, c.Command[1:]...)
	args := c.VersionArgs
	if len(args) == 0 {
		args = []string{"--version"}
	}
	argv = append(argv, args...)
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	envPath := os.Getenv("PATH")
	if x.CLIRoot != "" {
		envPath = filepath.Join(x.CLIRoot, "bin") + string(os.PathListSeparator) + envPath
	}
	env := []string{"PATH=" + envPath, "HOME=" + home, "XDG_CONFIG_HOME=" + home, "XDG_CACHE_HOME=" + home, "LANG=C.UTF-8", "PYTHONNOUSERSITE=1", "NPM_CONFIG_USERCONFIG=/dev/null", "PIP_CONFIG_FILE=/dev/null"}
	output, e := runLocalVersion(call, argv, home, env)
	if e != nil {
		var exit *exec.ExitError
		if call.Err() == nil && errors.As(e, &exit) && exit.ExitCode() >= 0 && exit.ExitCode() < 126 {
			s.Status = "version_unknown"
			return s
		}
		return cliFailure(s, "check_failed", "CLI_PROBE_FAILED")
	}
	after := cliIdentity(x, c)
	if after.Fingerprint != s.Fingerprint {
		return cliFailure(s, "changed", "CLI_SOFTWARE_CHANGED")
	}
	s.Version = cliversion.Parse(output)
	if s.Version == "" {
		s.Status = "version_unknown"
	}
	return s
}

// Only this private helper serializes command definitions into the probe container.
func dockerProbeTargets(x core.ExecutionConfig, targets []core.CLICommand, scan bool, identityOnly ...bool) (string, error) {
	if len(targets) > 128 {
		return "", core.Invalid("CLI_INVENTORY_LIMIT", "at most 128 explicit CLI entries may be inspected")
	}
	raw, e := json.Marshal(struct {
		Scan         bool              `json:"scan"`
		IdentityOnly bool              `json:"identity_only"`
		Root         string            `json:"root"`
		Targets      []core.CLICommand `json:"targets"`
	}{scan, len(identityOnly) > 0 && identityOnly[0], x.CLIRoot, targets})
	if len(raw) > 96<<10 {
		return "", core.Invalid("CLI_INVENTORY_LIMIT", "CLI inspection arguments are too large")
	}
	return string(raw), e
}
