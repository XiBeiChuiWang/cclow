//go:build linux || darwin

package environment

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLocalVersionProbeReapsBackgroundGroup(t *testing.T) {
	root := t.TempDir()
	pidFile := filepath.Join(root, "child")
	software(t, root, "tool", "sleep 60 >/dev/null 2>&1 &\necho $! > '"+pidFile+"'\necho 'tool 1.2.3'\n")
	if _, e := ProbeCLIs(t.Context(), core.ExecutionConfig{Driver: "local", CLIRoot: root}, nil, Options{}); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(pidFile)
	if e != nil {
		t.Fatal(e)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	if pid <= 0 {
		t.Fatal("missing child PID")
	}
	defer syscall.Kill(pid, syscall.SIGKILL)
	for range 30 {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("version probe left a background process running")
}
