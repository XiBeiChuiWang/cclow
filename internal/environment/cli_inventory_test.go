package environment

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func software(t *testing.T, root, name, body string) string {
	t.Helper()
	p := filepath.Join(root, "bin", name)
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0700); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestCLIProbeDiscoversInternalLinksAndRejectsEscapes(t *testing.T) {
	root := t.TempDir()
	exe := software(t, root, "good", "printf 'good 1.2.3\\n'\n")
	os.MkdirAll(filepath.Join(root, "packages"), 0700)
	actual := filepath.Join(root, "packages", "good")
	os.Rename(exe, actual)
	os.Symlink("../packages/good", exe)
	os.Symlink("/bin/sh", filepath.Join(root, "bin", "escape"))
	os.Symlink("missing", filepath.Join(root, "bin", "broken"))
	os.WriteFile(filepath.Join(root, "bin", "nonexec"), []byte("not executable"), 0600)
	items, e := ProbeCLIs(t.Context(), core.ExecutionConfig{Driver: "local", CLIRoot: root}, nil, Options{DataRoot: t.TempDir()})
	if e != nil {
		t.Fatal(e)
	}
	found := map[string]core.CLIToolStatus{}
	for _, s := range items {
		found[s.Name] = s
	}
	if len(found) != 4 || found["good"].Status != "available" || found["good"].Version != "1.2.3" || found["escape"].Status != "invalid_path" || found["broken"].Status != "not_installed" || found["nonexec"].Status != "not_executable" {
		t.Fatalf("bad discovery: %#v", found)
	}
}
func TestCLIProbeNeverInheritsSecretsOrCLIProfile(t *testing.T) {
	t.Setenv("CCLOW_MODEL_SECRET", "private")
	t.Setenv("ACCOUNT_SECRET", "private")
	root := t.TempDir()
	p := software(t, root, "clean", `test -z "$CCLOW_MODEL_SECRET$ACCOUNT_SECRET" || exit 23; test "$HOME" != "`+os.Getenv("HOME")+`" || exit 24; printf 'clean 2.0.1\n'`)
	x := core.ExecutionConfig{Driver: "local", CLIEnv: map[string]string{"ACCOUNT_SECRET": "secret:private"}, CLIAuth: []core.CLIAuthBinding{{ProviderID: "private", Mode: "project", ConnectionID: "secret"}}}
	out, e := ProbeCLIs(t.Context(), x, []core.CLICommand{{ID: "clean", Command: []string{p}}}, Options{DataRoot: t.TempDir()})
	if e != nil || len(out) != 1 || out[0].Status != "available" || out[0].Version != "2.0.1" {
		t.Fatal(out, e)
	}
}
func TestCLIProbeHonorsCancellationAndNeverPublishesRawOutput(t *testing.T) {
	root := t.TempDir()
	p := software(t, root, "wait", "printf 'secret-that-must-not-appear'; sleep 10\n")
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	out, e := ProbeCLIs(ctx, core.ExecutionConfig{Driver: "local"}, []core.CLICommand{{ID: "wait", Command: []string{p}}}, Options{DataRoot: t.TempDir()})
	if e == nil || time.Since(start) > 2*time.Second {
		t.Fatal("probe ignored cancellation", out, e)
	}
	for _, s := range out {
		if strings.Contains(s.Version, "secret") || strings.Contains(s.ErrorCode, "secret") {
			t.Fatal("raw output exposed")
		}
	}
}
func TestLocalCLIPinStopsFollowingAnUpgradedEntry(t *testing.T) {
	root := t.TempDir()
	p := software(t, root, "tool", "echo 'tool 1.0.0'")
	x := core.ExecutionConfig{Driver: "local", CLIRoot: root}
	pin := PinLocalCLI(x, core.CLICommand{ID: "tool", Command: []string{p}, FromRoot: true})
	if pin.Fingerprint == "" || pin.DependencyError != "" {
		t.Fatal("missing executable identity", pin)
	}
	os.WriteFile(p, []byte("#!/bin/sh\necho 'different 1.0.0'\n"), 0700)
	out, e := ProbeCLIs(t.Context(), x, []core.CLICommand{pin}, Options{DataRoot: t.TempDir()})
	if e != nil || len(out) != 1 || out[0].ErrorCode != "CLI_SOFTWARE_CHANGED" {
		t.Fatal("pinned binary replacement accepted", out, e)
	}
}

func TestCLIProbeAcceptsEmptySoftwareDirectory(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "bin"), 0700)
	items, e := ProbeCLIs(t.Context(), core.ExecutionConfig{Driver: "local", CLIRoot: root}, nil, Options{})
	if e != nil || len(items) != 0 {
		t.Fatal(items, e)
	}
}

func TestCLIInventoryFailedRefreshReplacesStaleSuccess(t *testing.T) {
	root := t.TempDir()
	software(t, root, "tool", "echo 'tool 1.0.0'")
	x := core.ExecutionConfig{Driver: "local", CLIRoot: root}
	m := NewCLIMonitor(Options{})
	if _, e := m.Refresh(t.Context(), "a/local", x, nil); e != nil {
		t.Fatal(e)
	}
	os.RemoveAll(filepath.Join(root, "bin"))
	os.Symlink("/bin", filepath.Join(root, "bin"))
	if _, e := m.Refresh(t.Context(), "a/local", x, nil); e == nil {
		t.Fatal("escaped directory accepted")
	}
	inv := m.Cached("a/local", x, nil)
	if inv.Status != "check_failed" || inv.ErrorCode != "CLI_PATH_ESCAPE" || len(inv.Items) != 0 {
		t.Fatal(inv)
	}
}

func TestCLIProbeUnsupportedVersionFlagRemainsUsableWithoutRange(t *testing.T) {
	root := t.TempDir()
	p := software(t, root, "tool", "exit 2")
	m := NewCLIMonitor(Options{})
	cfg := core.AgentConfig{TenantID: "a", Execution: &core.ExecutionConfig{Driver: "local"}, CLICommands: []core.CLICommand{{ID: "tool", Command: []string{p}}}}
	m.Pin(&cfg)
	if e := m.Validate(t.Context(), cfg); e != nil {
		t.Fatal("version-less existing CLI was disabled", e)
	}
	cfg.CLICommands[0].Constraints = []string{"^1.0.0"}
	if e := m.Validate(t.Context(), cfg); core.AsError(e).Code != "CLI_VERSION_UNKNOWN" {
		t.Fatal(e)
	}
}

func TestLegacyPATHCLIIsResolvedBeforePin(t *testing.T) {
	cfg := core.AgentConfig{Execution: &core.ExecutionConfig{Driver: "local"}, CLICommands: []core.CLICommand{{ID: "shell", Command: []string{"sh"}}}}
	m := NewCLIMonitor(Options{})
	m.Pin(&cfg)
	if cfg.CLICommands[0].DependencyError != "" || !filepath.IsAbs(cfg.CLICommands[0].Command[0]) {
		t.Fatal(cfg.CLICommands)
	}
	if e := m.Validate(t.Context(), cfg); e != nil {
		t.Fatal(e)
	}
}
func TestCLIPinDetectsAtomicReplacementWithPreservedMetadata(t *testing.T) {
	root := t.TempDir()
	p := software(t, root, "tool", "echo 'tool 1.0.0'\n")
	info, _ := os.Stat(p)
	cfg := core.AgentConfig{Execution: &core.ExecutionConfig{Driver: "local", CLIRoot: root}, CLICommands: []core.CLICommand{{ID: "tool", Command: []string{p}, Constraints: []string{"^1.0.0"}}}}
	m := NewCLIMonitor(Options{})
	m.Pin(&cfg)
	if e := m.Validate(t.Context(), cfg); e != nil {
		t.Fatal(e)
	}
	replacement := p + "-new"
	os.WriteFile(replacement, []byte("#!/bin/sh\necho 'tool 9.0.0'\n"), info.Mode().Perm())
	os.Chtimes(replacement, info.ModTime(), info.ModTime())
	os.Rename(replacement, p)
	if e := m.Validate(t.Context(), cfg); core.AsError(e).Code != "CLI_SOFTWARE_CHANGED" {
		t.Fatal("timestamp-preserving replacement accepted", e)
	}
}
