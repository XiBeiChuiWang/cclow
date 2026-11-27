package environment

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIMonitorGetDoesNotRunAndGuardEnforcesVersionAndPinnedIdentity(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, "executed")
	p := software(t, root, "tool", "touch '"+marker+"'; echo 'tool 1.2.3'\n")
	monitor := NewCLIMonitor(Options{DataRoot: t.TempDir()})
	x := core.ExecutionConfig{Driver: "local", CLIRoot: root}
	cmd := core.CLICommand{ID: "tool", Name: "tool", Command: []string{p}, FromRoot: true, Constraints: []string{"^1.0.0"}}
	if inv := monitor.Cached("a/local", x, []core.CLICommand{cmd}); inv.Status != "unchecked" {
		t.Fatal(inv)
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("GET ran software")
	}
	cfg := core.AgentConfig{Execution: &x, CLICommands: []core.CLICommand{cmd}}
	monitor.Pin(&cfg)
	if e := monitor.Validate(t.Context(), cfg); e != nil {
		t.Fatal(e)
	}
	os.Remove(marker)
	if e := monitor.Validate(t.Context(), cfg); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("version command rerun despite fresh identity cache")
	}
	cfg.CLICommands[0].Constraints = []string{"^2.0.0"}
	if e := monitor.Validate(t.Context(), cfg); core.AsError(e).Code != "CLI_VERSION_MISMATCH" {
		t.Fatal(e)
	}
	cfg.CLICommands[0].Constraints = nil
	os.WriteFile(p, []byte("#!/bin/sh\necho 'tool 1.4.0'\n"), 0700)
	if e := monitor.Validate(t.Context(), cfg); core.AsError(e).Code != "CLI_SOFTWARE_CHANGED" {
		t.Fatal("replacement accepted", e)
	}
}
