//go:build linux || darwin

package control

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"testing"
)

func TestLocalEnvironmentCheckUsesNoDockerAndReportsActualLimits(t *testing.T) {
	ex, err := environment.NewExecutor(environment.Options{DataRoot: t.TempDir(), Socket: "/no-docker.sock"}, []string{"local"})
	if err != nil {
		t.Fatal(err)
	}
	job := core.CheckJob{Resource: core.ControlResource{TenantID: "a"}, Operation: core.Operation{ID: "check"}, Config: core.AgentConfig{TenantID: "a", Execution: &core.ExecutionConfig{Driver: "local", TimeoutSeconds: 3}}}
	out, err := checkEnvironment(t.Context(), ex, job)
	if err != nil || out["driver"] != "local" || out["isolated_execution"] != false || out["cli_business_invoked"] != false {
		t.Fatal(out, err)
	}
	if limits := out["limits"].(map[string]bool); limits["memory"] || limits["cpu"] || limits["network"] || !limits["timeout"] {
		t.Fatal(limits)
	}
	job.Config.Execution.CLIMounts = map[string]string{"auth": "auth"}
	if _, err = checkEnvironment(t.Context(), ex, job); err == nil {
		t.Fatal("unsupported local mounts were silently ignored by check")
	}
}
