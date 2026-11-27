package environment_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type invocationAuth struct{ profile, profileEnv string }

func (a invocationAuth) ResolveCLIAuth(ctx context.Context, tenant, runID string, b core.CLIAuthBinding) (core.CLIAuthMaterial, error) {
	if runID == "" {
		return core.CLIAuthMaterial{}, core.Forbidden()
	}
	return core.CLIAuthMaterial{Env: map[string]string{"ACCOUNT_SECRET": "private-value"}, Profile: a.profile, ProfileEnv: a.profileEnv}, nil
}
func TestCLIAuthLocalInvocationEnvironmentAndRedaction(t *testing.T) {
	profile := t.TempDir()
	env, e := environment.NewLocal(environment.Options{DataRoot: t.TempDir(), CLIAuthResolver: invocationAuth{profile: profile}})
	if e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", Execution: &core.ExecutionConfig{Driver: "local", TimeoutSeconds: 5, CLIAuth: []core.CLIAuthBinding{{ProviderID: "p", Mode: "user"}}}}
	r, _ := localCall(t, env, cfg, "shell", map[string]string{"command": "printf '%s\\n%s' \"$HOME\" \"$ACCOUNT_SECRET\""})
	if r.ExitCode != 0 || !strings.Contains(r.Stdout, profile) || strings.Contains(r.Stdout, "private-value") || !strings.Contains(r.Stdout, "[REDACTED]") {
		t.Fatal(r)
	}
}
func TestCLIAuthProfileFilesAreRedactedFromModelOutput(t *testing.T) {
	profile := t.TempDir()
	if e := os.WriteFile(filepath.Join(profile, "credentials.json"), []byte(`{"access_token":"profile-only-secret","account":"one"}`), 0600); e != nil {
		t.Fatal(e)
	}
	env, e := environment.NewLocal(environment.Options{DataRoot: t.TempDir(), CLIAuthResolver: invocationAuth{profile: profile}})
	if e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", Execution: &core.ExecutionConfig{Driver: "local", TimeoutSeconds: 5, CLIAuth: []core.CLIAuthBinding{{ProviderID: "p", Mode: "user"}}}}
	r, _ := localCall(t, env, cfg, "shell", map[string]string{"command": "cat \"$HOME/credentials.json\""})
	if r.ExitCode != 0 || strings.Contains(r.Stdout, "profile-only-secret") || !strings.Contains(r.Stdout, "[REDACTED]") {
		t.Fatal("profile credential entered model output", r)
	}
}

func TestLegacyCLIProfileCannotReplaceSessionTemp(t *testing.T) {
	profile := t.TempDir()
	env, err := environment.NewLocal(environment.Options{DataRoot: t.TempDir(), CLIAuthResolver: invocationAuth{profile: profile, profileEnv: "TMPDIR"}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", Execution: &core.ExecutionConfig{
		Driver: "local", TimeoutSeconds: 5, CLIAuth: []core.CLIAuthBinding{{ProviderID: "legacy", Mode: "user"}},
	}}
	result, _ := localCall(t, env, cfg, "shell", map[string]string{"command": `test "$HOME" != "$TMPDIR" && test -d "$TMPDIR" && test -d "$XDG_CACHE_HOME"`})
	if result.ExitCode != 0 {
		t.Fatalf("account profile replaced session temp: %+v", result)
	}
}
