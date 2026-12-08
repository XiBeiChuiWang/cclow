package localexec

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func invocation(kind, args, id string) domain.Invocation {
	return domain.Invocation{
		Run:  domain.Run{ID: "run1", Tenant: "tenant1", ConversationID: "conversation1"},
		Call: domain.ToolCall{ID: id, Arguments: json.RawMessage(args), Definition: domain.ToolDefinition{Kind: kind}},
	}
}

func TestCommandJournalSurvivesExecutorRestartWithoutRepeating(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	in := invocation("shell", `{"command":"printf attempt >> counter; cat counter"}`, "call1")
	first := New(root, "").Execute(ctx, in)
	if first.State != "succeeded" || first.Text != "attempt" {
		t.Fatalf("first result %+v", first)
	}
	restarted := New(root, "")
	stored, ok := restarted.Inspect(ctx, in)
	if !ok || stored.State != first.State || stored.Text != first.Text {
		t.Fatalf("inspect %+v %v", stored, ok)
	}
	second := restarted.Execute(ctx, in)
	if second.Text != first.Text {
		t.Fatalf("repeated side effect: %+v", second)
	}
	read := restarted.Execute(ctx, invocation("file_read", `{"path":"counter"}`, "read"))
	if read.Text != "attempt" {
		t.Fatalf("unexpected counter: %+v", read)
	}
}

func TestTimedOutCommandIsUnknown(t *testing.T) {
	ex := New(t.TempDir(), "")
	in := invocation("shell", `{"command":"sleep 10"}`, "call1")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if result := ex.Execute(ctx, in); result.State != "unknown" {
		t.Fatalf("result %+v", result)
	}
	if result, ok := ex.Inspect(context.Background(), in); !ok || result.State != "unknown" {
		t.Fatalf("timeout journal must preserve outcome uncertainty: %+v, %t", result, ok)
	}
}

func TestFilesAreScopedAndWorkspaceLinksCannotEscape(t *testing.T) {
	ctx := context.Background()
	ex := New(t.TempDir(), "")
	file, err := ex.PutFile(ctx, "tenant1", "conversation1", "input.txt", "text/plain", "input", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	got, body, err := ex.OpenFile(ctx, "tenant1", "conversation1", file.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(body)
	body.Close()
	if err != nil || string(raw) != "payload" || file != got {
		t.Fatalf("file: %+v %s %v", got, raw, err)
	}
	if _, _, err = ex.OpenFile(ctx, "tenant2", "conversation1", file.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("tenant error: %v", err)
	}
	path := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	in := invocation("shell", `{}`, "link")
	in.Call.Arguments, _ = json.Marshal(map[string]string{"command": "ln -s '" + path + "' shortcut"})
	if result := ex.Execute(ctx, in); result.State != "succeeded" {
		t.Fatalf("link: %+v", result)
	}
	if result := ex.Execute(ctx, invocation("file_read", `{"path":"shortcut"}`, "read")); result.State != "failed" {
		t.Fatalf("read followed link: %+v", result)
	}
}

func TestCLIUsesVersionedEntryAndLiteralArguments(t *testing.T) {
	cliRoot := t.TempDir()
	path := filepath.Join(cliRoot, "echo", "1.0.0", "bin", "echo")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo echo v1.0.0; exit; fi\nprintf '%s|%s' \"$1\" \"$TEST_KEY\""), 0700); err != nil {
		t.Fatal(err)
	}
	ex := New(t.TempDir(), cliRoot)
	cfg := domain.CLIConfig{Entry: "echo/1.0.0/bin/echo", Version: "1.0.0"}
	if err := ex.CheckCLI(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	in := invocation("cli", `{"args":["$(echo wrong)"]}`, "cli")
	in.Resource.Data, _ = json.Marshal(cfg)
	in.Env = map[string]string{"TEST_KEY": "allow"}
	if result := ex.Execute(context.Background(), in); result.State != "succeeded" || result.Text != "$(echo wrong)|[redacted]" {
		t.Fatalf("unexpected result %+v", result)
	}
	if err := ex.CheckCLI(context.Background(), domain.CLIConfig{Entry: cfg.Entry, Version: "2.0.0"}); err == nil {
		t.Fatal("mismatched CLI version accepted")
	}
}

func TestSkillZIPReadsImmutableReferenceAndRejectsTraversal(t *testing.T) {
	ctx := context.Background()
	ex := New(t.TempDir(), "")
	pack := func(files map[string]string) *bytes.Reader {
		var buffer bytes.Buffer
		archive := zip.NewWriter(&buffer)
		for name, text := range files {
			file, err := archive.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(file, text); err != nil {
				t.Fatal(err)
			}
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		return bytes.NewReader(buffer.Bytes())
	}
	config, err := ex.PutSkill(ctx, "skill.zip", pack(map[string]string{"example/SKILL.md": "---\nname: example\ndescription: Demonstration\n---\nRead the reference", "example/references/help.md": "fixed content"}))
	if err != nil || config.Bundle == "" || config.Description != "Demonstration" {
		t.Fatalf("skill %+v %v", config, err)
	}
	in := invocation("skill", `{"path":"references/help.md"}`, "read-skill")
	in.Resource.Data, _ = json.Marshal(config)
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "fixed content" {
		t.Fatalf("reference %+v", got)
	}
	if _, err = ex.PutSkill(ctx, "skill.zip", pack(map[string]string{"SKILL.md": "body", "../escape": "outside"})); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unsafe upload was accepted: %v", err)
	}
}

func TestPublishedFileIsDiscoverableAndIndependentOfWorkspace(t *testing.T) {
	ctx := context.Background()
	ex := New(t.TempDir(), "")
	written := ex.Execute(ctx, invocation("file_write", `{"path":"reports/draft.txt","content":"snapshot"}`, "write"))
	if written.State != "succeeded" {
		t.Fatal(written)
	}
	published := ex.Execute(ctx, invocation("file_publish", `{"path":"reports/draft.txt"}`, "publish"))
	if published.State != "succeeded" || len(published.Files) != 1 {
		t.Fatal(published)
	}
	if got := ex.Execute(ctx, invocation("file_write", `{"path":"reports/draft.txt","content":"later content"}`, "overwrite")); got.State != "succeeded" {
		t.Fatal(got)
	}
	conversation, meta, err := ex.FindFile(ctx, "tenant1", published.Files[0].ID)
	if err != nil || conversation != "conversation1" || meta != published.Files[0] {
		t.Fatalf("lookup %q %+v %v", conversation, meta, err)
	}
	_, body, err := ex.OpenFile(ctx, "tenant1", conversation, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	content, err := io.ReadAll(body)
	if err != nil || string(content) != "snapshot" {
		t.Fatalf("download %s %v", content, err)
	}
}

func TestCLIHomeIsScopedToTenantAndConversation(t *testing.T) {
	ctx := context.Background()
	cliRoot := t.TempDir()
	path := filepath.Join(cliRoot, "echo", "1", "bin", "echo")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nif [ -f \"$HOME/account\" ]; then cat \"$HOME/account\"; else printf %s tenant-data > \"$HOME/account\"; printf %s fresh; fi"), 0700); err != nil {
		t.Fatal(err)
	}
	ex := New(t.TempDir(), cliRoot)
	in := invocation("cli", `{"args":[]}`, "call")
	in.Resource.Data, _ = json.Marshal(domain.CLIConfig{Entry: "echo/1/bin/echo", Version: "1"})
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "fresh" {
		t.Fatalf("first invocation %+v", got)
	}
	in.Call.ID = "same-conversation"
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "tenant-data" {
		t.Fatalf("same conversation %+v", got)
	}
	in.Run.ConversationID = "conversation2"
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "fresh" {
		t.Fatalf("different conversation %+v", got)
	}
	in.Run.Tenant = "tenant2"
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "fresh" {
		t.Fatalf("different tenant %+v", got)
	}
}

func TestMaterializedInputIsReadableAndWriteAliasesAreRejected(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	ex := New(root, "")
	input, err := ex.PutFile(ctx, "tenant1", "conversation1", "note.txt", "text/plain", "input", strings.NewReader("immutable"))
	if err != nil {
		t.Fatal(err)
	}
	path := "inputs/run1/" + input.ID + "/note.txt"
	in := invocation("file_read", `{}`, "attachment")
	in.Call.Arguments, _ = json.Marshal(map[string]string{"path": path})
	in.InputFiles = []domain.File{input}
	if got := ex.Execute(ctx, in); got.State != "succeeded" || got.Text != "immutable" {
		t.Fatalf("attachment read %+v", got)
	}
	if got := ex.Execute(ctx, invocation("shell", `{"command":"ln -s inputs input-alias"}`, "link")); got.State != "succeeded" {
		t.Fatalf("alias %+v", got)
	}
	if got := ex.Execute(ctx, invocation("file_write", `{"path":"input-alias/created/test.txt","content":"write"}`, "alias-write")); got.State != "failed" {
		t.Fatalf("alias write %+v", got)
	}
	if _, err := os.Stat(filepath.Join(root, "workspaces", "tenant1", "conversation1", "inputs", "created")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read-only input mount was modified: %v", err)
	}
}

func TestInstalledCLISkillPublishesImmutableBundle(t *testing.T) {
	ctx := context.Background()
	cli := t.TempDir()
	source := filepath.Join(cli, "skills", "demo-cli")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"SKILL.md": "---\ndescription: Cli companion\n---\nUse this CLI", "reference.md": "immutable reference"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ex := New(t.TempDir(), cli)
	published, err := ex.InstalledCLISkill(ctx, "demo-cli")
	if err != nil || !published.CLIOnly || published.Description != "Cli companion" || published.Bundle == "" {
		t.Fatalf("installed Skill snapshot = %+v, %v", published, err)
	}
	if err := os.WriteFile(filepath.Join(source, "reference.md"), []byte("new local content"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(published)
	got := ex.readSkill(domain.Resource{Data: raw}, "reference.md", 0)
	if got.State != "succeeded" || got.Text != "immutable reference" {
		t.Fatalf("published reference changed: %+v", got)
	}
	if _, err = ex.InstalledCLISkill(ctx, "../workspace"); err == nil {
		t.Fatal("CLI Skill loaded from outside the fixed directory")
	}
}

func TestNonzeroCommandWithPossibleExternalEffectRequiresConfirmation(t *testing.T) {
	ctx := context.Background()
	ex := New(t.TempDir(), "")
	in := invocation("shell", `{"command":"printf wrote > effect; exit 1"}`, "ambiguous-exit")
	result := ex.Execute(ctx, in)
	if result.State != "unknown" || !strings.Contains(result.Text, "exit code 1") {
		t.Fatalf("ambiguous failure was reported as definite: %+v", result)
	}
	stored, ok := ex.Inspect(ctx, in)
	if !ok || stored.State != "unknown" {
		t.Fatalf("ambiguous failure lost at restart: %+v, %t", stored, ok)
	}
}

func TestShellWorkspaceReusesSameConversationAndSeparatesOthers(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first := invocation("shell", `{"command":"printf workspace-proof > proof.txt; printf home-proof > \"$HOME/proof.txt\""}`, "write-proof")
	if result := New(dir, "").Execute(ctx, first); result.State != "succeeded" {
		t.Fatalf("initial Shell wrote no evidence: %+v", result)
	}
	inspect := invocation("shell", `{"command":"for f in proof.txt \"$HOME/proof.txt\"; do if [ -f \"$f\" ]; then cat \"$f\"; fi; done"}`, "read-proof")
	inspect.Run.ID = "follow-up"
	reopened := New(dir, "")
	if result := reopened.Execute(ctx, inspect); result.State != "succeeded" || result.Text != "workspace-proofhome-proof" {
		t.Fatalf("same conversation lost its workspace or home after reopening: %+v", result)
	}
	inspect.Run.ConversationID = "conversation2"
	if result := reopened.Execute(ctx, inspect); result.State != "succeeded" || result.Text != "" {
		t.Fatalf("a different conversation inherited files from the prior workspace: %+v", result)
	}
}

func TestShellBackgroundCannotContinueAfterRunCompletes(t *testing.T) {
	ctx := context.Background()
	executor := New(t.TempDir(), "")
	in := invocation("shell", `{"command":"(sleep 1; printf stopped-too-late > background-proof) </dev/null >/dev/null 2>&1 &"}`, "background")
	execution := executor.Execute(ctx, in)
	time.Sleep(1200 * time.Millisecond)
	result := executor.Execute(ctx, invocation("file_list", `{}`, "inspect-background"))
	if result.State != "succeeded" || strings.Contains(result.Text, "background-proof") {
		t.Fatalf("the Shell process group outlived its invocation: %+v", result)
	}
	if execution.State != "unknown" || !strings.Contains(execution.Text, "background processes") {
		t.Fatalf("a background effect must require confirmation: %+v", execution)
	}
}

func TestCLIKnownPreRequestValidationDoesNotBecomeUncertain(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://test-proxy.invalid:3128")
	t.Setenv("GH_TOKEN", "ambient-fixture-token")
	cliRoot := t.TempDir()
	path := filepath.Join(cliRoot, "fixture", "1", "bin", "fixture")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
test "$HTTPS_PROXY" = 'http://test-proxy.invalid:3128' || exit 10
test -z "$GH_TOKEN" || exit 11
printf 'fixture validation' >&2
exit 2
`
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ex := New(t.TempDir(), cliRoot)
	in := invocation("cli", `{"args":["docs","+create"]}`, "call")
	in.Resource.Data, _ = json.Marshal(domain.CLIConfig{Entry: "fixture/1/bin/fixture", Version: "1"})
	in.CLIFailedWithoutEffect = func(args []string, code int, stderr []byte) bool {
		return len(args) == 2 && args[1] == "+create" && code == 2 && string(stderr) == "fixture validation"
	}
	if got := ex.Execute(context.Background(), in); got.State != "failed" {
		t.Fatalf("validation failure should leave the conversation runnable: %+v", got)
	}
	in.Call.ID = "unknown"
	in.CLIFailedWithoutEffect = nil
	if got := ex.Execute(context.Background(), in); got.State != "unknown" {
		t.Fatalf("the same exit code alone does not prove no external effect: %+v", got)
	}
}
