package localexec

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestAgentBrowserUsesConversationSessionAndRejectsOverrides(t *testing.T) {
	t.Setenv("AGENT_BROWSER_ALLOWED_DOMAINS", "example.com,*.example.org")
	t.Setenv("AGENT_BROWSER_EXECUTABLE_PATH", "")
	cliRoot := t.TempDir()
	entry := "agent-browser/1.0.0/bin/agent-browser"
	binary := filepath.Join(cliRoot, entry)
	if err := os.MkdirAll(filepath.Dir(binary), 0700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
printf '%s\n%s\n%s\n' "$AGENT_BROWSER_SESSION" "$AGENT_BROWSER_SOCKET_DIR" "$@"
`
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ex := New(root, cliRoot)
	ctx := context.Background()
	in := invocation("cli", `{"args":["get","title"]}`, "browser-one")
	in.Resource.Data, _ = json.Marshal(domain.CLIConfig{Entry: entry, Version: "1.0.0"})

	run := func(ex *Executor, wantArgs ...string) []string {
		t.Helper()
		result := ex.Execute(ctx, in)
		lines := strings.Split(result.Text, "\n")
		if result.State != "succeeded" || len(lines) < 3 || lines[0] == "" || lines[1] == "" ||
			!strings.Contains(strings.Join(lines[2:], " "), strings.Join(wantArgs, " ")) {
			t.Fatalf("browser did not receive managed runtime settings: %+v", result)
		}
		if len(filepath.Join(lines[1], lines[0]+".sock")) > 103 {
			t.Fatalf("browser socket path exceeds Unix limit: %q", lines[1])
		}
		return lines[:2]
	}
	first := run(ex, "get title")
	t.Cleanup(func() {
		_ = os.Remove(filepath.Join(first[1], "config.json"))
		_ = os.Remove(first[1])
	})
	in.Call.ID = "browser-two"
	reopened := run(New(root, cliRoot), "get title")
	if first[0] != reopened[0] || first[1] != reopened[1] {
		t.Fatal("executor restart changed the conversation's browser")
	}
	in.Run.ConversationID = "conversation2"
	other := run(ex, "get title")
	if first[0] == other[0] {
		t.Fatal("two conversations were given the same browser")
	}
	in.Run.Tenant, in.Run.ConversationID = "tenant2", "conversation1"
	crossTenant := run(ex, "get title")
	if first[0] == crossTenant[0] {
		t.Fatal("two tenants were given the same browser")
	}
	in.Call.ID = "open-allowed"
	in.Call.Arguments = json.RawMessage(`{"args":["open","https://docs.example.org"]}`)
	run(ex, "open https://docs.example.org")
	for id, args := range map[string]string{
		"raw-cdp":      `{"args":["open","https://example.com","--auto-connect"]}`,
		"raw-session":  `{"args":["--session","default","get","title"]}`,
		"global-close": `{"args":["close","--all"]}`,
		"local-file":   `{"args":["open","file:///tmp/private"]}`,
		"escape-shot":  `{"args":["screenshot","../outside.png"]}`,
		"wrong-host":   `{"args":["open","https://example.com.invalid"]}`,
	} {
		in.Call.ID = id
		in.Call.Arguments = json.RawMessage(args)
		if result := ex.Execute(ctx, in); result.State != "failed" {
			t.Errorf("unsafe option reached the browser for %s: %+v", id, result)
		}
	}
}
