package config_test

import (
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dependencyConfig(t *testing.T) *config.Config {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: docs\ndescription: read documents\n---\nuse CLI"), 0600)
	os.WriteFile(filepath.Join(dir, "cclow.yaml"), []byte("schema_version: 1\nrequires:\n  cli:\n    - name: lark-cli\n      version: '^1.0.0'\n"), 0600)
	cfg := &config.Config{Environment: config.Environment{DataRoot: t.TempDir()}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "m", Endpoint: "https://example.test", ModelID: "m"}}, Environments: []config.EnvironmentProfile{{ID: "local", ExecutionConfig: core.ExecutionConfig{Driver: "local", CLIRoot: "/opt/tools"}}}, Skills: []core.SkillSource{{Path: dir}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "m", EnvironmentID: "local", SkillNames: []string{"docs"}, CLIBindingIDs: []string{}}}, Bindings: []config.Binding{{ID: "web", AgentID: "agent", Kind: "api"}}}}}
	if e := cfg.PrepareSkills(); e != nil {
		t.Fatal(e)
	}
	return cfg
}
func TestSkillAutomaticallyReusesOneCLIBindingAndAuthorization(t *testing.T) {
	cfg := dependencyConfig(t)
	cfg.Tenants[0].CLIBindings = []config.CLIBinding{{ID: "feishu", Provides: []string{"lark-cli"}, EnvironmentID: "local", Command: []string{"/opt/tools/bin/lark-cli"}, Auth: &core.CLIAuthBinding{ProviderID: "auth", Mode: "project", ConnectionID: "account"}}}
	got, e := cfg.Resolve("a", "web", "")
	if e != nil {
		t.Fatal(e)
	}
	if len(got.CLICommands) != 1 || got.CLICommands[0].ID != "feishu" || len(got.CLICommands[0].RequiredBy) != 1 || len(got.Execution.CLIAuth) != 1 {
		t.Fatal("dependency or account not inherited", got.CLICommands, got.Execution)
	}
	if len(cfg.Tenants[0].Agents[0].CLIBindingIDs) != 0 {
		t.Fatal("shared config mutated")
	}
}
func TestSkillRootFallbackAndExplicitAmbiguityWithoutBreakingConfiguration(t *testing.T) {
	cfg := dependencyConfig(t)
	got, e := cfg.Resolve("a", "web", "")
	if e != nil || len(got.CLICommands) != 1 || len(got.CLICommands[0].Command) != 1 || got.CLICommands[0].Command[0] != "/opt/tools/bin/lark-cli" {
		t.Fatal("no root fallback", got.CLICommands, e)
	}
	cfg.Tenants[0].CLIBindings = []config.CLIBinding{{ID: "one", Provides: []string{"lark-cli"}, EnvironmentID: "local", Command: []string{"/one"}}, {ID: "two", Provides: []string{"lark-cli"}, EnvironmentID: "local", Command: []string{"/two"}}}
	got, e = cfg.Resolve("a", "web", "")
	if e != nil || got.CLICommands[0].DependencyError != "CLI_DEPENDENCY_AMBIGUOUS" {
		t.Fatal("ambiguous silently selected or blocks startup", got.CLICommands, e)
	}
	cfg.Tenants[0].Agents[0].CLIBindingIDs = []string{"two"}
	got, e = cfg.Resolve("a", "web", "")
	if e != nil || got.CLICommands[0].ID != "two" || got.CLICommands[0].DependencyError != "" {
		t.Fatal(got.CLICommands, e)
	}
	cfg.Tenants[0].CLIBindings[1].EnvironmentID = "other"
	cfg.Tenants[0].Agents[0].CLIBindingIDs = nil
	got, e = cfg.Resolve("a", "web", "")
	if e != nil || got.CLICommands[0].ID != "one" {
		t.Fatal("wrong environment selected", got.CLICommands, e)
	}
}
func TestThirdPartySkillSupplementIsAppliedOnlyAtResolution(t *testing.T) {
	cfg := dependencyConfig(t)
	cfg.Tenants[0].Skills[0].CLIRequirements = []core.CLIRequirement{{Name: "jq", Version: ">=1.6"}}
	got, e := cfg.Resolve("a", "web", "")
	if e != nil || len(got.CLICommands) != 2 {
		t.Fatal("missing supplemental requirement", got.CLICommands, e)
	}
}
func TestCLIEnvironmentRootAndProvidesAreValidated(t *testing.T) {
	for _, addition := range []string{`"environments":[{"id":"local","driver":"local","cli_root":"relative"}],`, `"environments":[{"id":"local","driver":"local"}],"cli_bindings":[{"id":"tool","environment_id":"local","command":["/tool"],"provides":["../bad"]}],`} {
		body := strings.Replace(valid, `"database":`, `"environment":{"enabled_drivers":["local"]},"database":`, 1)
		body = strings.Replace(body, `"id":"tenant_a",`, `"id":"tenant_a",`+addition, 1)
		if _, e := load(t, body); e == nil {
			t.Fatal("invalid CLI configuration accepted")
		}
	}
}
