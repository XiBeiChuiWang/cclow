//go:build linux || darwin

package mcpclient_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/mcpclient"
	"os/exec"
	"strings"
	"testing"
)

func TestLocalHostMCPWithoutDocker(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python fixture unavailable")
	}
	t.Setenv("PLATFORM_MODEL_KEY", "must-not-inherit")
	m, err := mcpclient.New(t.Context(), mcpclient.Options{DataRoot: t.TempDir(), DockerSocket: "/no-docker.sock", EnabledDrivers: []string{"local"}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	cfg := core.AgentConfig{TenantID: "a", MCPServers: []core.MCPServer{{ID: "host", Transport: "stdio", Command: []string{python, "-u", "-c", localServer}, AllowedTools: []string{"counter"}, TimeoutSeconds: 3, Execution: &core.ExecutionConfig{Driver: "local", TimeoutSeconds: 3}}}}
	defs, err := m.ResolveDefinitions(t.Context(), cfg, "conv")
	if err != nil || len(defs) != 1 {
		t.Fatal(defs, err)
	}
	for _, count := range []string{"1", "2"} {
		r, err := m.Execute(context.Background(), invocation(defs[0], `{}`), cfg)
		if err != nil || r.Error != nil || !strings.Contains(string(r.Data), `\"counter\": `+count) || strings.Contains(string(r.Data), "must-not-inherit") {
			t.Fatal(string(r.Data), err)
		}
	}
	other, err := m.ResolveDefinitions(t.Context(), cfg, "other")
	if err != nil {
		t.Fatal(err)
	}
	v := invocation(other[0], `{}`)
	v.ConversationID = "other"
	r, err := m.Execute(t.Context(), v, cfg)
	if err != nil || !strings.Contains(string(r.Data), `\"counter\": 1`) {
		t.Fatal(r, err)
	}
	disabled, err := mcpclient.New(t.Context(), mcpclient.Options{DataRoot: t.TempDir(), EnabledDrivers: []string{"docker"}})
	if err != nil {
		t.Fatal(err)
	}
	defer disabled.Close()
	if _, err = disabled.ResolveDefinitions(t.Context(), cfg, "conv"); err == nil {
		t.Fatal("disabled host execution allowed")
	}
}
