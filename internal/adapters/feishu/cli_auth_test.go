package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestCLIAuthMessagesUsePrivateRecipientAndNeverReplyInGroup(t *testing.T) {
	m := New(nil, nil, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture","expire":7200}`)
			return
		}
		var payload map[string]string
		err := json.NewDecoder(r.Body).Decode(&payload)
		if err != nil || r.URL.Path != "/open-apis/im/v1/messages" || r.URL.Query().Get("receive_id_type") != "open_id" ||
			payload["receive_id"] != "ou_sender" || payload["msg_type"] != "interactive" {
			t.Errorf("consent was not directed privately to the sender")
		}
		fmt.Fprint(w, `{"code":0}`)
	}))
	defer server.Close()
	m.apiBase = server.URL
	if err := m.sendCLIAuthNotice(context.Background(), bindingConfig{AppID: "cli_fixture"}, "fixture", "ou_sender", "", "run", application.CLIAuthNotice{Text: "授权链接", URL: "https://github.com/login/device", Code: "ABCD-EFGH"}); err != nil {
		t.Fatal(err)
	}
}

func TestCLIAuthReplyContainsClickableLinkAndCode(t *testing.T) {
	m := New(nil, nil, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture","expire":7200}`)
			return
		}
		var payload struct {
			Type      string `json:"msg_type"`
			Content   string `json:"content"`
			Recipient string `json:"receive_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		var content struct {
			Schema string
			Body   struct {
				Elements []struct {
					Tag       string
					Content   string
					Behaviors []map[string]string
				}
			}
		}
		if err := json.Unmarshal([]byte(payload.Content), &content); err != nil {
			t.Error(err)
		}
		elements := content.Body.Elements
		if r.URL.Path != "/open-apis/im/v1/messages/om_source/reply" || payload.Type != "interactive" ||
			payload.Recipient != "" || content.Schema != "2.0" || len(elements) != 3 ||
			elements[1].Tag != "markdown" || !strings.Contains(elements[1].Content, "ABCD-EFGH") ||
			elements[2].Tag != "button" || len(elements[2].Behaviors) != 1 ||
			elements[2].Behaviors[0]["type"] != "open_url" ||
			elements[2].Behaviors[0]["default_url"] != "https://github.com/login/device" {
			t.Error("the original private message did not get a clickable authorization link and code")
		}
		fmt.Fprint(w, `{"code":0}`)
	}))
	defer server.Close()
	m.apiBase = server.URL
	notice := application.CLIAuthNotice{Text: "GitHub 授权", URL: "https://github.com/login/device", Code: "ABCD-EFGH"}
	if err := m.sendCLIAuthNotice(context.Background(), bindingConfig{AppID: "cli_fixture"}, "fixture", "ou_sender", "om_source", "run", notice); err != nil {
		t.Fatal(err)
	}
}

func TestPersonalCLIUsesUserIdentity(t *testing.T) {
	f := PersonalCLI{}
	got, err := f.Arguments([]string{"docs", "+fetch", "--as", "user"})
	if err != nil || !slices.Equal(got, []string{"docs", "+fetch", "--as", "user"}) {
		t.Fatalf("wrong args %v %v", got, err)
	}
	for _, args := range [][]string{{"docs", "+fetch", "--as=bot"}, {"docs", "+fetch", "--profile", "other"}, {"auth", "status"}} {
		if _, err := f.Arguments(args); err == nil {
			t.Fatalf("accepted unauthorized args %v", args)
		}
	}
}

func TestBotCLICredentialUsesSavedBindingAndOnlySuppliesAppToken(t *testing.T) {
	ctx := context.Background()
	bot := botResource("bot", "cli_fixture")
	account := domain.Resource{Tenant: bot.Tenant, Kind: "account", ID: "app-account", Enabled: true,
		Data: json.RawMessage(`{"provider":"platform:lark-cli","feishu_binding_id":"bot"}`)}
	catalog := fixtureStore{bindings: []domain.Resource{bot, account}}
	manager := New(catalog, fixtureCredentials{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil ||
			r.URL.Path != "/open-apis/auth/v3/tenant_access_token/internal" || body["app_id"] != "cli_fixture" || body["app_secret"] != "fixture" {
			t.Error("token request did not use the robot's configured app credentials")
		}
		fmt.Fprint(w, `{"code":0,"tenant_access_token":"fixture-app-token","expire":7200}`)
	}))
	defer server.Close()
	manager.apiBase = server.URL
	resolver := &application.PersonalCLIAccounts{Catalog: catalog, Secrets: fixtureCredentials{},
		Drivers: map[string]application.PersonalCLIDriver{"platform:lark-cli": PersonalCLI{Manager: manager}}}
	tool := domain.ToolDefinition{Scope: "platform", ResourceID: "lark-cli", Mode: "service", Account: account.ID}
	cred, err := resolver.ResolveCLIAccount(ctx, domain.Principal{Tenant: bot.Tenant}, tool)
	if err != nil {
		t.Fatal(err)
	}
	if cred.Env["LARKSUITE_CLI_APP_ID"] != "cli_fixture" ||
		cred.Env["LARKSUITE_CLI_APP_SECRET"] != "" || cred.Env["LARKSUITE_CLI_USER_ACCESS_TOKEN"] != "" ||
		cred.Env["LARKSUITE_CLI_TENANT_ACCESS_TOKEN"] != "fixture-app-token" || cred.Env["LARKSUITE_CLI_STRICT_MODE"] != "bot" {
		t.Fatal("the bot credential should contain only the configured app ID, bot selection, and short-lived app token")
	}
	if cred.ReadOnlyCommand == nil {
		t.Fatal("the app account must answer auth status without invoking the CLI")
	}
	status, handled := cred.ReadOnlyCommand([]string{"auth", "status"})
	if !handled || !strings.Contains(status, `"identity":"bot"`) || !strings.Contains(status, `"authorized":true`) ||
		strings.Contains(status, "fixture-app-token") {
		t.Fatalf("expected managed status without credentials, got %q", status)
	}
	if _, handled := cred.ReadOnlyCommand([]string{"auth", "status", "--profile=other"}); handled {
		t.Fatal("status accepted a profile override")
	}
	got, err := cred.Arguments([]string{"docs", "+create", "--title", "报告"})
	if err != nil || !slices.Equal(got, []string{"docs", "+create", "--title", "报告", "--as", "bot"}) {
		t.Fatalf("wrong bot arguments %v, %v", got, err)
	}
	for _, args := range [][]string{{"docs", "+create", "--as=user"}, {"docs", "+create", "--profile", "other"}, {"auth", "login"}} {
		if _, err := cred.Arguments(args); err == nil {
			t.Fatalf("accepted an identity or credential override: %v", args)
		}
	}
	catalog.bindings[0].Enabled = false
	if _, err := resolver.ResolveCLIAccount(ctx, domain.Principal{Tenant: bot.Tenant}, tool); !errors.Is(err, application.ErrCLIAuthRequired) {
		t.Fatalf("disabled robot retained a usable cached credential: %v", err)
	}
}
