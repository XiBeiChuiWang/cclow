package localexec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestManagedCLIInputUsesPrivateTransportAndRedactsResults(t *testing.T) {
	root, cliRoot := t.TempDir(), t.TempDir()
	path := filepath.Join(cliRoot, "test-cli", "1.0.0", "bin", "test-cli")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\ntest \"$XDG_DATA_HOME\" = \"$HOME\" && cat\n"), 0700); err != nil {
		t.Fatal(err)
	}
	in := domain.Invocation{
		Run:      domain.Run{Tenant: "project", ConversationID: "conversation", ID: "run"},
		Call:     domain.ToolCall{ID: "call", Definition: domain.ToolDefinition{Kind: "cli"}},
		Resource: domain.Resource{Data: json.RawMessage("{\"entry\":\"test-cli/1.0.0/bin/test-cli\",\"software_version\":\"1.0.0\"}")},
		CLIInput: &domain.CLIInput{Secret: []byte("short-lived-credential-only"), ExpiresAt: time.Now().Add(time.Hour)},
	}
	result := New(root, cliRoot).Execute(t.Context(), in)
	if result.State != "succeeded" || result.Text != "[redacted]" {
		t.Fatalf("unexpected result %v", result)
	}
}

func TestManagedCLIOutputRedactsSecretAtCaptureBoundary(t *testing.T) {
	secret := strings.Repeat("cli-secret", 6400)
	prefix := strings.Repeat("a", maxToolText-8)
	out := &limitedOutput{remaining: maxToolText + len(secret)}
	_, _ = out.Write([]byte(prefix + secret + strings.Repeat("b", 100)))
	got := redactCLIOutput(out, secret)
	if !out.truncated || !strings.HasPrefix(got, prefix+"[redacted]") || strings.Contains(got, "cli-secret") {
		t.Fatal("credential that crosses the output limit was not fully redacted")
	}
}
