package githubcli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestDeviceFlowFollowsPollingIntervalsAndVerifiesGitHubIdentity(t *testing.T) {
	var polls int
	var waited []time.Duration
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/device/code":
			checkForm(t, r, map[string]string{"client_id": "registered-app", "scope": "offline_access"})
			writeJSON(w, `{"device_code":"fixture-device","user_code":"ABCD-EFGH","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`)
		case "/login/oauth/access_token":
			checkForm(t, r, map[string]string{"client_id": "registered-app", "device_code": "fixture-device", "grant_type": "urn:ietf:params:oauth:grant-type:device_code"})
			polls++
			switch polls {
			case 1:
				writeJSON(w, `{"error":"authorization_pending"}`)
			case 2:
				writeJSON(w, `{"error":"slow_down","interval":12}`)
			case 3:
				writeJSON(w, `{"access_token":"fixture-access","refresh_token":"fixture-refresh","expires_in":28800,"refresh_token_expires_in":15897600,"token_type":"bearer","scope":"repo, read:org"}`)
			default:
				t.Error("device flow kept polling after authorization")
			}
		case "/user":
			if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer fixture-access" {
				t.Error("user identity was not verified with the returned access token")
			}
			writeJSON(w, `{"id":251,"login":"octocat"}`)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
		}
	}))
	defer stub.Close()
	g := newTestOAuth(stub, now)
	g.oauth.wait = func(_ context.Context, d time.Duration) error {
		waited = append(waited, d)
		return nil
	}
	data, note, err := g.AuthorizeToken(t.Context(), domain.Principal{Tenant: "project", User: "user"}, func(n application.CLIAuthNotice) error {
		if n.URL != "https://github.com/login/device" || n.Code != "ABCD-EFGH" {
			t.Errorf("unexpected device notification %+v", n)
		}
		return nil
	})
	if err != nil || note != " 已绑定 GitHub 账号 octocat。" || !reflect.DeepEqual(waited, []time.Duration{5 * time.Second, 5 * time.Second, 12 * time.Second}) {
		t.Fatalf("device flow result note=%q, waits=%v, error=%v", note, waited, err)
	}
	var saved oauthCredential
	if json.Unmarshal(data, &saved) != nil || saved.UserID != 251 || saved.Login != "octocat" || saved.ClientID != g.ClientID ||
		!saved.ExpiresAt.Equal(now.Add(8*time.Hour)) || !saved.RefreshExpiresAt.After(saved.ExpiresAt) {
		t.Fatal("device flow did not return verified identity and both expiry bounds")
	}
	metadata, err := githubAccountMetadata(t, g, data)
	if err != nil || metadata.ProviderAccountID != "251" || metadata.Login != "octocat" || metadata.Issuer != "github.com" ||
		!slices.Equal(metadata.Scopes, []string{"repo", "read:org"}) ||
		metadata.ExpiresAt == nil || !metadata.ExpiresAt.Equal(now.Add(8*time.Hour)) ||
		metadata.RefreshExpiresAt == nil || !metadata.RefreshExpiresAt.Equal(now.Add(184*24*time.Hour)) {
		t.Fatalf("unexpected verified metadata: %+v; %v", metadata, err)
	}
}

func TestRefreshRotationIsReturnedEvenIfIdentityProbeTemporarilyFails(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var polls, probes int
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			checkForm(t, r, map[string]string{"client_id": "registered-app", "refresh_token": "previous-refresh", "grant_type": "refresh_token"})
			polls++
			writeJSON(w, `{"access_token":"rotated-access","refresh_token":"rotated-refresh","expires_in":28800,"refresh_token_expires_in":15897600,"token_type":"bearer"}`)
		case "/user":
			if r.Header.Get("Authorization") != "Bearer rotated-access" {
				t.Error("user identity was not verified with the rotated access token")
			}
			probes++
			if probes == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			writeJSON(w, `{"id":251,"login":"new-octocat"}`)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
		}
	}))
	defer stub.Close()
	g := newTestOAuth(stub, now)
	old := []byte(`{"version":1,"client_id":"registered-app","github_user_id":251,"github_login":"octocat","access_token":"previous-access","refresh_token":"previous-refresh","expires_at":"2026-12-01T00:01:00Z","refresh_expires_at":"2026-12-01T01:00:00Z","scopes":["repo"]}`)
	env, rotated, err := g.ResolveToken(t.Context(), domain.Principal{Tenant: "project", User: "user"}, old)
	if err == nil || errors.Is(err, application.ErrCLIAuthRequired) || len(env.Env) != 0 || len(rotated) == 0 {
		t.Fatal("a transient identity check must withhold GH_TOKEN but preserve an already-rotated credential")
	}
	env, next, err := g.ResolveToken(t.Context(), domain.Principal{Tenant: "project", User: "user"}, rotated)
	if err != nil || env.Env["GH_TOKEN"] != "rotated-access" || len(env.Env) != 1 || polls != 1 {
		t.Fatalf("rechecked rotated credential: polls=%d error=%v", polls, err)
	}
	var saved oauthCredential
	if json.Unmarshal(next, &saved) != nil || saved.UserID != 251 || saved.Login != "new-octocat" || saved.RefreshToken != "rotated-refresh" {
		t.Fatal("the refreshed credential did not preserve the GitHub account and rotate the refresh token")
	}
	metadata, err := githubAccountMetadata(t, g, next)
	if err != nil || metadata.ProviderAccountID != "251" || metadata.Login != "new-octocat" ||
		!slices.Equal(metadata.Scopes, []string{"repo"}) {
		t.Fatalf("refresh omitted known scopes or verified login: %+v; %v", metadata, err)
	}
}

func TestGitHubPersonalCLIMetadataAllowsOptionalOAuthFieldsToBeAbsent(t *testing.T) {
	g := Personal{ClientID: "registered-app"}
	data := []byte(`{"version":1,"client_id":"registered-app","github_user_id":251,"github_login":"octocat","access_token":"previous-access"}`)
	metadata, err := githubAccountMetadata(t, g, data)
	if err != nil || metadata.ProviderAccountID != "251" || metadata.Login != "octocat" || metadata.Issuer != "github.com" ||
		metadata.DisplayName != "" || len(metadata.Scopes) != 0 || metadata.ExpiresAt != nil || metadata.RefreshExpiresAt != nil {
		t.Fatalf("unexpected metadata: %+v; %v", metadata, err)
	}
	g.ClientID = "different-app"
	if _, err := githubAccountMetadata(t, g, data); err == nil {
		t.Fatal("metadata accepted a credential issued to a different GitHub app")
	}
}

func TestGitHubPersonalCLIExpiredGrantWithoutRefreshRequiresConsent(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s for an expired credential without refresh", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer stub.Close()
	g := newTestOAuth(stub, now)
	data := []byte(`{"version":1,"client_id":"registered-app","github_user_id":251,"github_login":"octocat","access_token":"previous-access","expires_at":"2026-11-30T23:59:59Z"}`)
	env, updated, err := g.ResolveToken(t.Context(), domain.Principal{Tenant: "project"}, data)
	if !errors.Is(err, application.ErrCLIAuthRequired) || len(env.Env) != 0 || len(updated) != 0 {
		t.Fatalf("expected a new consent prompt without credentials, got %v", err)
	}
}

func githubAccountMetadata(t *testing.T, driver Personal, data []byte) (domain.CLIAccountMetadata, error) {
	t.Helper()
	reader, ok := any(driver).(interface {
		AccountMetadata(domain.Principal, []byte) (domain.CLIAccountMetadata, error)
	})
	if !ok {
		t.Fatal("GitHub CLI driver does not expose account metadata")
	}
	return reader.AccountMetadata(domain.Principal{Tenant: "project", User: "user"}, data)
}

func TestGitHubCredentialFailuresDistinguishExpiredIdentityAndTransientErrors(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, userResponse, refreshResponse string
		status                              int
		expiresAt                           time.Time
		wantReauthorize                     bool
	}{
		{"different GitHub account", `{"id":252,"login":"different"}`, "", 200, now.Add(time.Hour), true},
		{"permission denied by policy", "", "", 403, now.Add(time.Hour), false},
		{"invalid refresh grant", "", `{"error":"bad_refresh_token"}`, 200, now.Add(-time.Minute), true},
		{"transient refresh", "", `{"error":"temporarily_unavailable","error_description":"provider detail"}`, 200, now.Add(-time.Minute), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					if tc.userResponse == "" && tc.status == 200 {
						t.Error("sent an unverified token to /user")
					}
					w.WriteHeader(tc.status)
					writeJSON(w, tc.userResponse)
				case "/login/oauth/access_token":
					if tc.refreshResponse == "" {
						t.Error("refreshed without a credential rejection or approaching expiry")
					}
					writeJSON(w, tc.refreshResponse)
				default:
					t.Errorf("unexpected request path %s", r.URL.Path)
				}
			}))
			defer stub.Close()
			g := newTestOAuth(stub, now)
			env, next, err := g.ResolveToken(t.Context(), domain.Principal{Tenant: "project"}, tokenFixture(t, now, tc.expiresAt))
			if err == nil || errors.Is(err, application.ErrCLIAuthRequired) != tc.wantReauthorize || len(env.Env) != 0 || len(next) != 0 {
				t.Fatalf("unexpected error class or credential state: %v", err)
			}
		})
	}
}

func newTestOAuth(server *httptest.Server, now time.Time) Personal {
	return Personal{ClientID: "registered-app", oauth: &oauthOptions{
		client: server.Client(), site: server.URL, api: server.URL, now: func() time.Time { return now },
	}}
}

func tokenFixture(t *testing.T, now, expires time.Time) []byte {
	t.Helper()
	data, err := json.Marshal(oauthCredential{
		Version: 1, ClientID: "registered-app", Login: "octocat", UserID: 251,
		AccessToken: "previous-access", RefreshToken: "previous-refresh",
		ExpiresAt: expires, RefreshExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func checkForm(t *testing.T, r *http.Request, expected map[string]string) {
	t.Helper()
	if r.Method != http.MethodPost || r.Header.Get("Accept") != "application/json" || r.ParseForm() != nil {
		t.Error("OAuth request did not use the documented JSON response format and form-encoded POST")
		return
	}
	for field, value := range expected {
		if r.Form.Get(field) != value {
			t.Errorf("missing or invalid OAuth form field %s", field)
		}
	}
	if r.Form.Has("client_secret") {
		t.Error("GitHub device flow unexpectedly sent a client secret")
	}
}

func writeJSON(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(text))
}
