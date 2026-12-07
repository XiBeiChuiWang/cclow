package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestFeishuPersonalOAuthRotatesTokensWithoutLocalProfile(t *testing.T) {
	manager := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_fixture")}}, fixtureCredentials{}, nil)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/v1/device_authorization":
			id, secret, ok := r.BasicAuth()
			if !ok || id != "cli_fixture" || secret != "fixture" || r.FormValue("scope") != "docx:document:create offline_access" {
				t.Error("unexpected device authorization parameters")
			}
			fmt.Fprint(w, `{"verification_uri_complete":"https://accounts.feishu.cn/device","device_code":"fixture-device","expires_in":30,"interval":1}`)
		case "/oauth/v3/token":
			switch r.Header.Get("Content-Type") {
			case "application/x-www-form-urlencoded":
				if r.FormValue("device_code") != "fixture-device" ||
					r.FormValue("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
					t.Error("unexpected device token parameters")
				}
				fmt.Fprint(w, `{"code":0,"access_token":"fixture-access","refresh_token":"fixture-refresh","expires_in":7200,"refresh_token_expires_in":604800,"token_type":"Bearer","scope":"docx:document:create offline_access"}`)
			case "application/json":
				var form map[string]string
				if err := json.NewDecoder(r.Body).Decode(&form); err != nil || form["refresh_token"] != "fixture-refresh" ||
					form["grant_type"] != "refresh_token" || form["client_secret"] != "fixture" {
					t.Error("unexpected refresh parameters")
				}
				fmt.Fprint(w, `{"code":0,"access_token":"fixture-new-access","refresh_token":"fixture-new-refresh","expires_in":7200,"refresh_token_expires_in":604800,"token_type":"Bearer","scope":"docx:document:create offline_access"}`)
			default:
				t.Error("unexpected OAuth content type")
			}
		case "/open-apis/authen/v1/user_info":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer fixture-") {
				t.Error("missing user access token")
			}
			fmt.Fprint(w, `{"code":0,"data":{"open_id":"ou_alice"}}`)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	manager.apiBase = server.URL
	driver := PersonalCLI{Manager: manager, Scopes: "docx:document:create", oauthBase: server.URL}
	principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice"}
	data, _, err := driver.AuthorizeToken(context.Background(), principal, func(notice application.CLIAuthNotice) error {
		if notice.URL != "https://accounts.feishu.cn/device" {
			t.Fatal("missing clickable authorization URL")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var token feishuCLIToken
	if err := json.Unmarshal(data, &token); err != nil {
		t.Fatal(err)
	}
	token.ExpiresAt = time.Now().Add(-time.Minute)
	data, err = json.Marshal(token)
	if err != nil {
		t.Fatal(err)
	}
	env, updated, err := driver.ResolveToken(context.Background(), principal, data)
	if err != nil || env["LARKSUITE_CLI_USER_ACCESS_TOKEN"] != "fixture-new-access" ||
		env["LARKSUITE_CLI_APP_ID"] != "cli_fixture" || len(env) != 2 {
		t.Fatalf("rotated OAuth credential did not reach the CLI: %v", err)
	}
	if err := json.Unmarshal(updated, &token); err != nil || token.Refresh != "fixture-new-refresh" {
		t.Fatal("rotated refresh credential was lost")
	}
}

func TestFeishuPersonalCLIRejectsPreviouslySavedNativeProfiles(t *testing.T) {
	manager := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_fixture")}}, fixtureCredentials{}, nil)
	driver := PersonalCLI{Manager: manager}
	principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice"}
	_, _, err := driver.ResolveToken(context.Background(), principal, []byte(`{".lark-cli/config.json":"cHJldmlvdXMtcHJvZmlsZQ=="}`))
	if !errors.Is(err, application.ErrCLIAuthRequired) {
		t.Fatalf("expected a new consent prompt, got %v", err)
	}
}

func TestFeishuCLIOnlyClassifiesDocumentValidationBeforeRequest(t *testing.T) {
	driver := PersonalCLI{}
	problem := []byte(`{"ok":false,"error":{"type":"validation","subtype":"invalid_argument","param":"--content"}}`)
	if !driver.FailedBeforeRequest([]string{"docs", "+create", "--as", "user"}, 2, problem) {
		t.Fatal("known argument rejection must not pause the conversation")
	}
	if driver.FailedBeforeRequest([]string{"docs", "+create"}, 4, problem) ||
		driver.FailedBeforeRequest([]string{"docs", "+create"}, 2, []byte("request timed out")) ||
		driver.FailedBeforeRequest([]string{"docs", "+update"}, 2, problem) {
		t.Fatal("weak error evidence must preserve unknown tool outcomes")
	}
}
