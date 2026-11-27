package environment

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDockerCLIProbeUsesSelectedImageWithoutAccounts(t *testing.T) {
	var definition map[string]any
	removed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/create"):
			json.NewDecoder(r.Body).Decode(&definition)
			w.WriteHeader(201)
			fmt.Fprint(w, `{"Id":"probe"}`)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(204)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/json"):
			fmt.Fprint(w, `{"State":{"Running":false,"ExitCode":0}}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/logs"):
			io.WriteString(w, `[{"id":"tool","name":"tool","command":["/tools/bin/tool"],"status":"available","software_version":"1.2.3","checked_at":"2026-11-27T00:00:00Z"}]`)
		case r.Method == "DELETE":
			removed = true
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	image := "fixture@sha256:" + strings.Repeat("a", 64)
	x := core.ExecutionConfig{Driver: "docker", Image: image, UID: 1000, GID: 1000, CLIRoot: "/tools", CLIEnv: map[string]string{"SECRET": "secret:x"}, CLIAuth: []core.CLIAuthBinding{{ProviderID: "account", Mode: "project", ConnectionID: "private"}}}
	out, e := ProbeCLIs(t.Context(), x, nil, Options{DataRoot: t.TempDir(), BaseURL: server.URL, Client: server.Client()})
	if e != nil || len(out) != 1 || !removed {
		t.Fatal(out, e, removed)
	}
	host := definition["HostConfig"].(map[string]any)
	if definition["Image"] != image || definition["User"] != "1000:1000" || host["NetworkMode"] != "none" || host["ReadonlyRootfs"] != true {
		t.Fatal(definition)
	}
	raw, _ := json.Marshal(definition)
	if strings.Contains(string(raw), "secret:x") || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "cli-profiles") {
		t.Fatal("account information reached probe")
	}
	if mounts, ok := host["Mounts"].([]any); ok && len(mounts) > 0 {
		t.Fatal("unexpected profile/host mounts", mounts)
	}
}
func TestDockerCLIProbeRealImage(t *testing.T) {
	image := os.Getenv("CCLOW_TEST_DOCKER_IMAGE")
	if image == "" {
		t.Skip("optional pinned local image")
	}
	out, e := ProbeCLIs(t.Context(), core.ExecutionConfig{Driver: "docker", Image: image, UID: 1000, GID: 1000}, []core.CLICommand{{ID: "python", Command: []string{"/usr/local/bin/python3"}}}, Options{DataRoot: t.TempDir(), Socket: os.Getenv("CCLOW_TEST_DOCKER_SOCKET")})
	if e != nil || len(out) != 1 || out[0].Status != "available" || out[0].Version == "" {
		t.Fatal(out, e)
	}
	x := core.ExecutionConfig{Driver: "docker", Image: image, UID: 1000, GID: 1000}
	commands := []core.CLICommand{{ID: "python", Command: []string{"python3"}}}
	m := NewCLIMonitor(Options{DataRoot: t.TempDir(), Socket: os.Getenv("CCLOW_TEST_DOCKER_SOCKET")})
	if _, e = m.Refresh(t.Context(), "a/env", x, commands); e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", Execution: &x, CLICommands: commands}
	m.Pin(&cfg)
	if e = m.Validate(t.Context(), cfg); e != nil {
		t.Fatal("identity changed across probe containers", e)
	}
}

func dockerCLIResultFixture(t *testing.T, result func() []byte, created *int) Options {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/create"):
			*created++
			w.WriteHeader(201)
			fmt.Fprint(w, `{"Id":"probe"}`)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(204)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/json"):
			fmt.Fprint(w, `{"State":{"Running":false,"ExitCode":0}}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/logs"):
			raw := result()
			for len(raw) > 0 {
				n := min(len(raw), 4096)
				header := make([]byte, 8)
				header[0] = 1
				binary.BigEndian.PutUint32(header[4:], uint32(n))
				w.Write(header)
				w.Write(raw[:n])
				raw = raw[n:]
			}
		case r.Method == "DELETE":
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	return Options{DataRoot: t.TempDir(), BaseURL: server.URL, Client: server.Client()}
}
func TestDockerCLIInventoryAcceptsLargeFramedResults(t *testing.T) {
	statuses := []core.CLIToolStatus{}
	for i := range 200 {
		statuses = append(statuses, core.CLIToolStatus{ID: fmt.Sprint(i), Name: fmt.Sprint(i), Command: []string{"/tools/" + strings.Repeat("x", 200)}, ResolvedPath: "/tools/" + strings.Repeat("x", 200), Version: "1.0.0", Fingerprint: strings.Repeat("a", 64), Status: "available"})
	}
	raw, _ := json.Marshal(statuses)
	if len(raw) <= 64<<10 || len(raw) > 256<<10 {
		t.Fatal("fixture must span old limit", len(raw))
	}
	created := 0
	o := dockerCLIResultFixture(t, func() []byte { return raw }, &created)
	items, e := ProbeCLIs(t.Context(), core.ExecutionConfig{Driver: "docker", Image: "fixture@sha256:" + strings.Repeat("a", 64)}, nil, o)
	if e != nil || len(items) != 200 {
		t.Fatal(len(items), e)
	}
}
func TestDockerCLIGuardChecksIdentityDespiteFreshInventory(t *testing.T) {
	created := 0
	missing := false
	o := dockerCLIResultFixture(t, func() []byte {
		status := core.CLIToolStatus{ID: "tool", Name: "tool", Command: []string{"/tools/bin/tool"}, ResolvedPath: "/tools/bin/tool", Version: "1.0.0", Fingerprint: "original", Status: "available", CheckedAt: time.Now().UTC()}
		if missing {
			status.Status = "not_installed"
			status.ErrorCode = "CLI_DEPENDENCY_MISSING"
		}
		raw, _ := json.Marshal([]core.CLIToolStatus{status})
		return raw
	}, &created)
	m := NewCLIMonitor(o)
	x := core.ExecutionConfig{Driver: "docker", Image: "fixture@sha256:" + strings.Repeat("a", 64)}
	cmd := core.CLICommand{ID: "tool", Command: []string{"/tools/bin/tool"}}
	if _, e := m.Refresh(t.Context(), "a/env", x, []core.CLICommand{cmd}); e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", Execution: &x, CLICommands: []core.CLICommand{cmd}}
	m.Pin(&cfg)
	missing = true
	if e := m.Validate(t.Context(), cfg); core.AsError(e).Code != "CLI_DEPENDENCY_MISSING" {
		t.Fatal("fresh cache bypassed actual executable identity", e)
	}
	if created < 2 {
		t.Fatal("runtime did not inspect actual image")
	}
}
func TestDockerCLIProtocolResolvesLegacyPATHCommand(t *testing.T) {
	payload, e := dockerProbeTargets(core.ExecutionConfig{}, []core.CLICommand{{ID: "shell", Command: []string{"sh"}}}, false)
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.CommandContext(t.Context(), "python3", "-c", cliProbePython, payload)
	output, e := cmd.Output()
	if e != nil {
		t.Fatal(e)
	}
	var items []core.CLIToolStatus
	if json.Unmarshal(output, &items) != nil || len(items) != 1 || !filepath.IsAbs(items[0].ResolvedPath) || items[0].ErrorCode != "" {
		t.Fatal(string(output))
	}
}

func TestDockerCLIRealMountedReplacementInvalidatesPinnedRun(t *testing.T) {
	image := os.Getenv("CCLOW_TEST_DOCKER_IMAGE")
	if image == "" {
		t.Skip("optional pinned local image")
	}
	data := t.TempDir()
	pkg := filepath.Join(data, "cli", scoped("a"), "pkg")
	os.MkdirAll(filepath.Join(pkg, "bin"), 0755)
	executable := filepath.Join(pkg, "bin", "tool")
	os.WriteFile(executable, []byte("#!/bin/sh\necho 'tool 1.0.0'\n"), 0755)
	info, _ := os.Stat(executable)
	x := core.ExecutionConfig{Driver: "docker", Image: image, UID: 1000, GID: 1000, CLIMounts: map[string]string{"software": "pkg"}}
	commands := []core.CLICommand{{ID: "tool", Command: []string{"/cli/software/bin/tool"}, Constraints: []string{"^1.0.0"}}}
	m := NewCLIMonitor(Options{DataRoot: data, Socket: os.Getenv("CCLOW_TEST_DOCKER_SOCKET")})
	if _, e := m.Refresh(t.Context(), "a/env", x, commands); e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", Execution: &x, CLICommands: commands}
	m.Pin(&cfg)
	if e := m.Validate(t.Context(), cfg); e != nil {
		t.Fatal("unchanged mounted software rejected", e)
	}
	replacement := executable + "-new"
	os.WriteFile(replacement, []byte("#!/bin/sh\necho 'tool 9.0.0'\n"), 0755)
	os.Chtimes(replacement, info.ModTime(), info.ModTime())
	os.Rename(replacement, executable)
	if e := m.Validate(t.Context(), cfg); core.AsError(e).Code != "CLI_SOFTWARE_CHANGED" {
		t.Fatal("mounted replacement not rejected", e)
	}
}
