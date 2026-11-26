package config_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/config"
)

func driverBody(drivers string, execution string) string {
	body := strings.Replace(valid, `"id":"tenant_a",`, `"id":"tenant_a","execution":`+execution+`,`, 1)
	if drivers != "" {
		body = strings.Replace(body, `"database":`, `"environment":{"enabled_drivers":`+drivers+`},"database":`, 1)
	}
	return body
}
func TestLocalExecutionRequiresDeploymentOptIn(t *testing.T) {
	body := driverBody(`["local"]`, `{"driver":"local","timeout_seconds":3}`)
	cfg, err := config.Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := cfg.Resolve("tenant_a", "binding_a", "")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(resolved.Execution)
	if !strings.Contains(string(raw), `"driver":"local"`) || resolved.Execution.MemoryMiB != 0 || resolved.Execution.TimeoutSeconds != 3 {
		t.Fatalf("unexpected local policy: %s", raw)
	}
	for name, bad := range map[string]string{
		"implicit local":         driverBody("", `{"driver":"local"}`),
		"disabled local":         driverBody(`["docker"]`, `{"driver":"local"}`),
		"unknown driver":         driverBody(`["local"]`, `{"driver":"auto"}`),
		"unknown enabled driver": driverBody(`["auto"]`, `{"driver":"local"}`),
		"image":                  driverBody(`["local"]`, `{"driver":"local","image":"python:latest"}`),
		"memory":                 driverBody(`["local"]`, `{"driver":"local","memory_mib":256}`),
		"network":                driverBody(`["local"]`, `{"driver":"local","network":"none"}`),
		"mount":                  driverBody(`["local"]`, `{"driver":"local","cli_mounts":{"auth":"auth"}}`),
		"HOME":                   driverBody(`["local"]`, `{"driver":"local","cli_env_refs":{"HOME":"CLI_HOME"}}`),
		"model key":              driverBody(`["local"]`, `{"driver":"local","cli_env_refs":{"TOKEN":"MODEL_KEY"}}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := config.Parse([]byte(bad)); err == nil {
				t.Fatal("unsafe or unsupported execution policy accepted")
			}
		})
	}
}
func TestLegacyExecutionStaysDocker(t *testing.T) {
	cfg, err := config.Parse([]byte(driverBody("", `{"image":"python@sha256:`+strings.Repeat("a", 64)+`"}`)))
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := cfg.Resolve("tenant_a", "binding_a", "")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(resolved.Execution)
	if !strings.Contains(string(raw), `"driver":"docker"`) {
		t.Fatalf("legacy driver not pinned: %s", raw)
	}
}
