package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestFeishuPersonalOAuthRotatesTokensWithoutLocalProfile(t *testing.T) {
	manager := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_fixture")}}, fixtureCredentials{}, nil)
	var identityChecks atomic.Int32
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
				fmt.Fprint(w, `{"code":0,"access_token":"fixture-new-access","refresh_token":"fixture-new-refresh","expires_in":7200,"refresh_token_expires_in":604800,"token_type":"Bearer"}`)
			default:
				t.Error("unexpected OAuth content type")
			}
		case "/open-apis/authen/v1/user_info":
			identityChecks.Add(1)
			switch r.Header.Get("Authorization") {
			case "Bearer fixture-access":
				fmt.Fprint(w, `{"code":0,"data":{"open_id":"ou_alice","name":"Alice"}}`)
			case "Bearer fixture-new-access":
				fmt.Fprint(w, `{"code":0,"data":{"open_id":"ou_alice","name":"Alice Yu"}}`)
			default:
				t.Error("missing user access token")
			}
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	manager.apiBase = server.URL
	driver := PersonalCLI{Manager: manager, Scopes: "docx:document:create", oauthBase: server.URL}
	principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice", UserIssuer: "cli_fixture"}
	data, _, err := driver.AuthorizeToken(context.Background(), principal, func(notice application.CLIAuthNotice) error {
		if notice.URL != "https://accounts.feishu.cn/device" {
			t.Fatal("missing clickable authorization URL")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	checkMetadata := func(data []byte, name string) {
		t.Helper()
		metadata, err := feishuAccountMetadata(t, driver, principal, data)
		if err != nil || metadata.ProviderAccountID != "ou_alice" ||
			metadata.DisplayName != name || metadata.Issuer != "cli_fixture" ||
			!slices.Equal(metadata.Scopes, []string{"docx:document:create", "offline_access"}) ||
			metadata.ExpiresAt == nil || !metadata.ExpiresAt.After(time.Now()) ||
			metadata.RefreshExpiresAt == nil || !metadata.RefreshExpiresAt.After(*metadata.ExpiresAt) {
			t.Fatalf("unexpected verified metadata: %+v; %v", metadata, err)
		}
	}
	checkMetadata(data, "Alice")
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
	if err != nil || env.Env["LARKSUITE_CLI_USER_ACCESS_TOKEN"] != "fixture-new-access" ||
		env.Env["LARKSUITE_CLI_APP_ID"] != "cli_fixture" || len(env.Env) != 2 {
		t.Fatalf("rotated OAuth credential did not reach the CLI: %v", err)
	}
	if err := json.Unmarshal(updated, &token); err != nil || token.Refresh != "fixture-new-refresh" {
		t.Fatal("rotated refresh credential was lost")
	}
	checkMetadata(updated, "Alice Yu")
	if checks := identityChecks.Load(); checks != 2 {
		t.Fatalf("expected one identity check at each token issuance, got %d", checks)
	}
}

func TestFeishuPersonalCLIMetadataRequiresSavedProviderIdentity(t *testing.T) {
	driver := PersonalCLI{}
	principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice", UserIssuer: "cli_fixture"}
	for _, tc := range []struct{ name, data string }{
		{"missing OpenID", `{"app_id":"cli_fixture","access_token":"fixture","expires_at":"2026-12-01T00:00:00Z"}`},
		{"different user", `{"app_id":"cli_fixture","open_id":"ou_other","access_token":"fixture","expires_at":"2026-12-01T00:00:00Z"}`},
		{"different app", `{"app_id":"cli_other","open_id":"ou_alice","access_token":"fixture","expires_at":"2026-12-01T00:00:00Z"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := feishuAccountMetadata(t, driver, principal, []byte(tc.data)); !errors.Is(err, application.ErrCLIAuthRequired) {
				t.Fatalf("expected a new consent prompt, got %v", err)
			}
		})
	}
}

func TestFeishuPersonalCLIAuthorizationRequiresVerifiedIssuer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("started device authorization without a verified Feishu issuer")
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	manager := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_fixture")}}, fixtureCredentials{}, nil)
	driver := PersonalCLI{Manager: manager, oauthBase: server.URL}
	principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice"}
	_, _, err := driver.AuthorizeToken(t.Context(), principal, func(application.CLIAuthNotice) error {
		t.Error("unverified sender received an authorization link")
		return nil
	})
	if !errors.Is(err, application.ErrCLIAuthRequired) {
		t.Fatalf("expected authorization rejection, got %v", err)
	}
}

func TestFeishuPersonalCLIRequiresConsentForUnrefreshableGrant(t *testing.T) {
	for _, tc := range []struct {
		name, refresh, response string
	}{
		{name: "no refresh token"},
		{name: "invalid refresh grant", refresh: "previous-refresh", response: `{"error":"invalid_grant"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/oauth/v3/token" || tc.response == "" {
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				fmt.Fprint(w, tc.response)
			}))
			defer server.Close()
			manager := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_fixture")}}, fixtureCredentials{}, nil)
			manager.apiBase = server.URL
			driver := PersonalCLI{Manager: manager, oauthBase: server.URL}
			principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice", UserIssuer: "cli_fixture"}
			data, err := json.Marshal(feishuCLIToken{
				feishuCLIIdentity: feishuCLIIdentity{OpenID: "ou_alice"},
				AppID:             "cli_fixture", Access: "expired-access", ExpiresAt: time.Now().Add(-time.Minute),
				Refresh: tc.refresh, RefreshAt: time.Now().Add(time.Hour),
			})
			if err != nil {
				t.Fatal(err)
			}
			env, updated, err := driver.ResolveToken(t.Context(), principal, data)
			if !errors.Is(err, application.ErrCLIAuthRequired) || len(env.Env) != 0 || len(updated) != 0 {
				t.Fatalf("expected a new consent prompt without credentials, got %v", err)
			}
		})
	}
}

func TestFeishuPersonalCLIRotatedGrantSurvivesTransientIdentityCheck(t *testing.T) {
	for _, tc := range []struct {
		name       string
		userStatus int
		response   string
		keepGrant  bool
	}{
		{name: "temporarily unavailable", userStatus: http.StatusServiceUnavailable, keepGrant: true},
		{name: "different user", userStatus: http.StatusOK, response: `{"code":0,"data":{"open_id":"ou_other"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/oauth/v3/token":
					fmt.Fprint(w, `{"code":0,"access_token":"rotated-access","refresh_token":"rotated-refresh","expires_in":7200,"refresh_token_expires_in":604800,"token_type":"Bearer"}`)
				case "/open-apis/authen/v1/user_info":
					w.WriteHeader(tc.userStatus)
					fmt.Fprint(w, tc.response)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			manager := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_fixture")}}, fixtureCredentials{}, nil)
			manager.apiBase = server.URL
			driver := PersonalCLI{Manager: manager, oauthBase: server.URL}
			principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice", UserIssuer: "cli_fixture"}
			data, err := json.Marshal(feishuCLIToken{
				feishuCLIIdentity: feishuCLIIdentity{OpenID: "ou_alice"},
				AppID:             "cli_fixture", Access: "expired-access", ExpiresAt: time.Now().Add(-time.Minute),
				Refresh: "previous-refresh", RefreshAt: time.Now().Add(time.Hour),
			})
			if err != nil {
				t.Fatal(err)
			}
			env, updated, err := driver.ResolveToken(t.Context(), principal, data)
			if err == nil || len(env.Env) != 0 || (len(updated) != 0) != tc.keepGrant {
				t.Fatalf("unexpected credential state after identity check: %v", err)
			}
			if tc.keepGrant {
				var token feishuCLIToken
				if json.Unmarshal(updated, &token) != nil || token.Refresh != "rotated-refresh" {
					t.Fatal("the rotated refresh credential was lost")
				}
			}
		})
	}
}

func feishuAccountMetadata(t *testing.T, driver PersonalCLI, principal domain.Principal, data []byte) (domain.CLIAccountMetadata, error) {
	t.Helper()
	reader, ok := any(driver).(interface {
		AccountMetadata(domain.Principal, []byte) (domain.CLIAccountMetadata, error)
	})
	if !ok {
		t.Fatal("Feishu CLI driver does not expose account metadata")
	}
	return reader.AccountMetadata(principal, data)
}

func TestFeishuPersonalCLIRejectsPreviouslySavedNativeProfiles(t *testing.T) {
	manager := New(fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_fixture")}}, fixtureCredentials{}, nil)
	driver := PersonalCLI{Manager: manager}
	principal := domain.Principal{Tenant: "project", App: "feishu:bot", User: "ou_alice", UserIssuer: "cli_fixture"}
	_, _, err := driver.ResolveToken(context.Background(), principal, []byte(`{".lark-cli/config.json":"cHJldmlvdXMtcHJvZmlsZQ=="}`))
	if !errors.Is(err, application.ErrCLIAuthRequired) {
		t.Fatalf("expected a new consent prompt, got %v", err)
	}
}

func TestFeishuCLIOnlyClassifiesDocumentValidationBeforeRequest(t *testing.T) {
	driver := PersonalCLI{}
	problem := []byte(`{"ok":false,"error":{"type":"validation","subtype":"invalid_argument","param":"--content"}}`)
	if !driver.FailedWithoutEffect([]string{"docs", "+create", "--as", "user"}, 2, problem) {
		t.Fatal("known argument rejection must not pause the conversation")
	}
	if driver.FailedWithoutEffect([]string{"docs", "+create"}, 4, problem) ||
		driver.FailedWithoutEffect([]string{"docs", "+create"}, 2, []byte("request timed out")) ||
		driver.FailedWithoutEffect([]string{"docs", "+update"}, 2, problem) {
		t.Fatal("weak error evidence must preserve unknown tool outcomes")
	}
}

func TestFeishuCLIRecognizesDocumentCreatePermissionDenial(t *testing.T) {
	driver := PersonalCLI{}
	args := []string{"docs", "+create", "--as", "bot"}
	denial := []byte(`{"ok":false,"identity":"bot","error":{"type":"authorization","subtype":"app_scope_not_applied","code":99991672,"missing_scopes":["docx:document","docx:document:create"]}}`)
	if !driver.FailedWithoutEffect(args, 3, denial) {
		t.Fatal("a definitive rejection of the create request must not pause the run")
	}
	upload := []byte(`{"ok":false,"identity":"bot","error":{"type":"authorization","subtype":"app_scope_not_applied","code":99991672,"missing_scopes":["docs:document.media:upload"]}}`)
	if driver.FailedWithoutEffect(args, 3, upload) || driver.FailedWithoutEffect([]string{"docs", "+update"}, 3, denial) {
		t.Fatal("a rejection that may have followed a write must remain unknown")
	}
}
