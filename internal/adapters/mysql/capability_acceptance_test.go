package mysql

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/httpapi"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/localexec"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func TestPlatformSkillPublishRejectsMissingDependencyAndKeepsRevision(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	enableCapabilityProject(t, store, ctx, p)
	files := localexec.New(t.TempDir(), t.TempDir())
	admin := capabilityAdmin(t, store, files)
	skillID := p.Tenant + "_skill"
	cleanCapabilityPlatformResource(t, store, "skill", skillID)

	preview := func(text string) domain.SkillConfig {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "SKILL.md")
		check(t, err)
		_, err = part.Write([]byte(text))
		check(t, err)
		check(t, form.Close())
		response := admin("/admin/v1/skills/preview", form.FormDataContentType(), body.Bytes())
		requireCapabilityHTTPStatus(t, response, http.StatusOK)
		var got domain.SkillConfig
		check(t, json.Unmarshal(response.Body.Bytes(), &got))
		return got
	}
	original := preview("---\nname: fixture\ndescription: Original release\n---\nUse the original steps.")
	skill := domain.Resource{ID: skillID, Kind: "skill", Enabled: true, Data: storeJSON(t, original)}
	requireCapabilityHTTPStatus(t, admin("/admin/v1/resources", "application/json", storeJSON(t, skill)), http.StatusCreated)

	agent, err := store.GetResource(ctx, p.Tenant, "agent", "agent", 0)
	check(t, err)
	v := domain.Agent{Skills: []domain.Ref{{Scope: "platform", ID: skillID}}}
	agent.Data = storeJSON(t, v)
	agent, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	updated := preview("---\nname: fixture\ndescription: Replacement release\n---\nUse the new CLI steps.")
	cliRef := domain.Ref{Scope: "project", ID: "fixture"}
	updated.RequiresCLI = []domain.Ref{cliRef}
	skill.Version = 1
	skill.Data = storeJSON(t, updated)
	rejected := admin("/admin/v1/resources", "application/json", storeJSON(t, skill))
	requireCapabilityHTTPStatus(t, rejected, http.StatusBadRequest)
	if !strings.Contains(rejected.Body.String(), p.Tenant+"/agent") {
		t.Fatalf("missing dependency did not identify the affected Agent: %s", rejected.Body.String())
	}
	current, err := store.GetResource(ctx, "", "skill", skillID, 0)
	check(t, err)
	if current.Version != 1 {
		t.Fatalf("rejected release became active: %+v", current)
	}

	_, err = store.PutResource(ctx, domain.Resource{
		Tenant: p.Tenant, ID: cliRef.ID, Kind: "cli", Enabled: true,
		Data: storeJSON(t, domain.CLIConfig{Entry: "fixture/1.0.0/bin/fixture", Version: "1.0.0"}),
	}, 0)
	check(t, err)
	v.CLI = []domain.Binding{{Ref: cliRef}}
	agent.Data = storeJSON(t, v)
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	requireCapabilityHTTPStatus(t, admin("/admin/v1/resources", "application/json", storeJSON(t, skill)), http.StatusOK)
	for _, tc := range []struct {
		revision int64
		want     string
	}{{1, original.Text}, {2, updated.Text}} {
		recorded, err := store.GetResource(ctx, "", "skill", skillID, tc.revision)
		check(t, err)
		got := files.Execute(ctx, domain.Invocation{
			Run:      domain.Run{ID: "run", Tenant: p.Tenant, ConversationID: "conversation"},
			Call:     domain.ToolCall{ID: fmt.Sprintf("call_%d", tc.revision), Definition: domain.ToolDefinition{Kind: "skill"}},
			Resource: recorded,
		})
		if got.State != "succeeded" || got.Text != tc.want {
			t.Fatalf("wrong snapshot for revision %d: %+v", tc.revision, got)
		}
	}
}

func TestLegacySkillShellFlagDoesNotControlAgentTools(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	enableCapabilityProject(t, store, ctx, p)
	files := localexec.New(t.TempDir(), t.TempDir())
	admin := capabilityAdmin(t, store, files)
	skill := domain.Resource{
		Tenant: p.Tenant, Kind: "skill", ID: "legacy", Enabled: true,
		Data: json.RawMessage(`{"text":"Use the project guide.","requires_shell":true}`),
	}
	requireCapabilityHTTPStatus(t, admin("/admin/v1/resources", "application/json", storeJSON(t, skill)), http.StatusCreated)

	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	agent.Data = storeJSON(t, domain.Agent{
		Model:  domain.Ref{Scope: "project", ID: "first"},
		Skills: []domain.Ref{{Scope: "project", ID: skill.ID}},
	})
	requireCapabilityHTTPStatus(t, admin("/admin/v1/resources", "application/json", storeJSON(t, agent)), http.StatusOK)

	conversation := create(t, store, ctx, p, "legacy-skill")
	run := submit(t, store, ctx, p, conversation, "legacy-skill", "check available tools")
	worker := &runtime.Worker{
		Store: store, Local: files,
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			if !slices.ContainsFunc(req.Tools, func(tool domain.ToolDefinition) bool { return tool.Kind == "skill" && tool.ResourceID == skill.ID }) {
				t.Fatal("legacy Skill was not available")
			}
			if slices.ContainsFunc(req.Tools, func(tool domain.ToolDefinition) bool { return tool.Kind == "shell" }) {
				t.Fatal("legacy Skill enabled Shell for the Agent")
			}
			return domain.ModelResponse{Text: "checked tools"}, nil
		}),
	}
	check(t, worker.ProcessNext(ctx, "legacy-skill"))
	requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
}

func TestCLIRecordedVersionExecutesWithAccountAndDoesNotLeakToShell(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	enableCapabilityProject(t, store, ctx, p)
	cliRoot := t.TempDir()
	files := localexec.New(t.TempDir(), cliRoot)
	admin := capabilityAdmin(t, store, files)
	cli := domain.Resource{Tenant: p.Tenant, ID: "fixture", Kind: "cli", Enabled: true}

	install := func(version string) domain.CLIConfig {
		t.Helper()
		entry := filepath.Join("fixture", version, "bin", "fixture")
		target := filepath.Join(cliRoot, entry)
		check(t, os.MkdirAll(filepath.Dir(target), 0700))
		script := fmt.Sprintf("#!/bin/sh\nif test \"$1\" = --version; then printf 'fixture %s'; elif test \"$FIXTURE_TOKEN\" = fixture-owned; then printf 'authenticated %s'; else printf unavailable; fi", version, version)
		check(t, os.WriteFile(target, []byte(script), 0700))
		return domain.CLIConfig{Entry: filepath.ToSlash(entry), Version: version}
	}
	one, two := install("1.0.0"), install("2.0.0")
	cli.Data = storeJSON(t, one)
	requireCapabilityHTTPStatus(t, admin("/admin/v1/resources", "application/json", storeJSON(t, cli)), http.StatusCreated)

	secrets, err := application.NewSecrets(store, strings.Repeat("42", 32))
	check(t, err)
	cipher, err := secrets.Seal(p.Tenant, "fixture-credential", "fixture-owned")
	check(t, err)
	_, err = store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, ID: "fixture-credential", Kind: "secret", Enabled: true, Data: storeJSON(t, map[string]string{"ciphertext": cipher})}, 0)
	check(t, err)
	_, err = store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, ID: "service", Kind: "account", Enabled: true, Data: storeJSON(t, domain.Account{Provider: "project:fixture", SecretEnv: map[string]string{"FIXTURE_TOKEN": "fixture-credential"}})}, 0)
	check(t, err)

	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	agent.Data = storeJSON(t, domain.Agent{Model: domain.Ref{Scope: "project", ID: "first"}, Shell: true, CLI: []domain.Binding{{Ref: domain.Ref{Scope: "project", ID: "fixture"}, Mode: "service", Account: "service"}}})
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	conversation := create(t, store, ctx, p, "cli-revision")
	run := submit(t, store, ctx, p, conversation, "cli-acceptance", "check version isolation")
	cli.Version, cli.Data = 1, storeJSON(t, two)
	attempt := 0
	worker := &runtime.Worker{
		Store: store, Local: files, Secrets: secrets,
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			attempt++
			switch attempt {
			case 1:
				for _, tool := range req.Tools {
					if tool.Kind == "cli" && tool.Revision == 1 {
						requireCapabilityHTTPStatus(t, admin("/admin/v1/resources", "application/json", storeJSON(t, cli)), http.StatusOK)
						return domain.ModelResponse{Calls: []domain.ToolCall{
							{ID: "cli_call", Name: tool.Name, Arguments: json.RawMessage(`{"args":[]}`)},
							{ID: "shell_call", Name: "shell", Arguments: json.RawMessage(`{"command":"if test -z \"$FIXTURE_TOKEN\"; then printf clean-shell; else printf leaked; fi"}`)},
						}}, nil
					}
				}
				t.Fatal("first CLI revision was not offered to the model")
			case 2:
				for _, tool := range req.Tools {
					if tool.Kind == "cli" && tool.Revision == 2 {
						return domain.ModelResponse{Text: "checked both tools"}, nil
					}
				}
				t.Fatal("published CLI revision was not available on the next call")
			}
			return domain.ModelResponse{}, fmt.Errorf("unexpected model call %d", attempt)
		}),
	}
	check(t, worker.ProcessNext(ctx, "cli-acceptance"))
	run = requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	if len(run.Tools) != 2 || run.Tools[0].Definition.Revision != 1 || run.Tools[0].Result != "authenticated 1.0.0" || run.Tools[1].Result != "clean-shell" {
		t.Fatalf("incorrect CLI revision, credential or shell isolation: %+v", run.Tools)
	}
}

func TestMissingPersonalCLIAccountRequestsConsentBeforeStarting(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	enableCapabilityProject(t, store, ctx, p)
	cliID := p.Tenant + "_cli"
	cleanCapabilityPlatformResource(t, store, "cli", cliID)
	_, err := store.PutResource(ctx, domain.Resource{Kind: "cli", ID: cliID, Enabled: true,
		Data: storeJSON(t, domain.CLIConfig{Entry: "fixture/1/bin/fixture", Version: "1"})}, 0)
	check(t, err)
	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	agent.Data = storeJSON(t, domain.Agent{
		Model: domain.Ref{Scope: "project", ID: "first"},
		CLI:   []domain.Binding{{Ref: domain.Ref{Scope: "platform", ID: cliID}, Mode: "personal"}},
	})
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	conversation := create(t, store, ctx, p, "cli-consent")
	run := submit(t, store, ctx, p, conversation, "cli-consent", "use my account")
	requested := 0
	modelCalls := 0
	worker := &runtime.Worker{
		Store: store,
		CLIAuthRequired: func(r domain.Run, tool domain.ToolDefinition) string {
			requested++
			if r.User != p.User || r.App != p.App || tool.ResourceID != cliID {
				t.Fatal("authorization routed to the wrong caller or tool")
			}
			return "请查看这条消息的授权入口。"
		},
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			modelCalls++
			if modelCalls == 1 {
				return domain.ModelResponse{Calls: []domain.ToolCall{
					{ID: "cli-call", Name: "cli_" + cliID, Arguments: json.RawMessage(`{"args":["repo","list"]}`)},
				}}, nil
			}
			return domain.ModelResponse{Text: "请查看授权私信。"}, nil
		}),
	}
	check(t, worker.ProcessNext(ctx, "cli-consent"))
	run = requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	if requested != 1 || len(run.Tools) != 1 || run.Tools[0].State != "failed" || !strings.Contains(run.Tools[0].Result, "请查看这条消息的授权入口") {
		t.Fatalf("authorization was not handled before execution: %d, %+v", requested, run.Tools)
	}
}

func enableCapabilityProject(t *testing.T, store *Store, ctx context.Context, p domain.Principal) {
	t.Helper()
	cleanCapabilityPlatformResource(t, store, "tenant", p.Tenant)
	_, err := store.PutResource(ctx, domain.Resource{ID: p.Tenant, Kind: "tenant", Enabled: true, Data: json.RawMessage(`{}`)}, 0)
	check(t, err)
}

func cleanCapabilityPlatformResource(t *testing.T, store *Store, kind, id string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := store.db.ExecContext(ctx, "DELETE FROM resource_revisions WHERE tenant_id='' AND kind=? AND id=?", kind, id)
		check(t, err)
		_, err = store.db.ExecContext(ctx, "DELETE FROM resources WHERE tenant_id='' AND kind=? AND id=?", kind, id)
		check(t, err)
	})
}

func capabilityAdmin(t *testing.T, store *Store, files *localexec.Executor) func(string, string, []byte) *ut.ResponseRecorder {
	t.Helper()
	engine := server.New()
	api := &httpapi.API{Store: store, Files: files}
	api.Register(engine, "test-admin", "test-password", false)
	body := []byte(`{"username":"test-admin","password":"test-password"}`)
	login := ut.PerformRequest(engine.Engine, http.MethodPost, "/admin/v1/session", &ut.Body{Body: bytes.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"})
	requireCapabilityHTTPStatus(t, login, http.StatusOK)
	cookie, err := http.ParseSetCookie(string(login.Result().Header.Peek("Set-Cookie")))
	check(t, err)
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	check(t, json.Unmarshal(login.Body.Bytes(), &session))
	return func(path, contentType string, data []byte) *ut.ResponseRecorder {
		return ut.PerformRequest(engine.Engine, http.MethodPost, path, &ut.Body{Body: bytes.NewReader(data), Len: len(data)},
			ut.Header{Key: "Content-Type", Value: contentType}, ut.Header{Key: "Cookie", Value: cookie.Name + "=" + cookie.Value},
			ut.Header{Key: "X-CSRF-Token", Value: session.CSRF})
	}
}

func requireCapabilityHTTPStatus(t *testing.T, response *ut.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("HTTP %d wanted %d: %s", response.Code, status, response.Body.String())
	}
}
