package control_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func authManager(t *testing.T) (*control.Manager, core.Principal) {
	t.Helper()
	ctx := context.Background()
	s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	t.Setenv("AUTH_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32)))
	cfg := &config.Config{PublicURL: "https://auth.example", Database: config.Database{DSNEnv: "DB"}, MasterKeyEnv: "AUTH_MASTER", Environment: config.Environment{DataRoot: t.TempDir(), EnabledDrivers: []string{"local"}}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "base", Endpoint: "https://example.com", ModelID: "base", APIKeyEnv: "MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelProfileID: "base"}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}, {ID: "feishu", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{AppID: "app", GroupPolicy: "all", AppSecretEnv: "APP_SECRET", VerificationTokenEnv: "VERIFY"}}}}}, AccessKeys: []config.AccessKey{{TenantID: "a", SubjectID: "app", KeyEnv: "APP"}}}
	m, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	return m, core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "admin"}
}
func authRun(t *testing.T, m *control.Manager, user, contextKind string) core.Run {
	t.Helper()
	ctx := context.Background()
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "app", UserID: &user}
	if contextKind != "" {
		p.SubjectID = "channel:feishu"
		p.Access = core.ChannelAccess("feishu", contextKind)
	}
	c, _, e := m.Store.CreateConversation(ctx, p, core.CreateConversation{AgentID: "agent", BindingID: "api"}, core.NewID("k"))
	if e != nil {
		t.Fatal(e)
	}
	r, _, e := m.Store.SubmitRun(ctx, p, c.ID, core.CreateRun{CredentialContext: contextKind, SourceRequestID: core.NewID("req"), Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "hello"}}}}, core.NewID("k"), core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "api", MaxSteps: 3})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestCLIAuthTwoUsersGroupRevocation(t *testing.T) {
	m, admin := authManager(t)
	ctx := context.Background()
	_, e := m.CreateCLIAuthProvider(ctx, admin, core.CLIAuthProvider{ID: "p", Kind: "static_env"})
	if e != nil {
		t.Fatal(e)
	}
	var ids []string
	for _, u := range []string{"one", "two"} {
		c, e := m.CreateCLIConnection(ctx, admin, core.CreateCLIConnection{ProviderID: "p", Mode: "user", UserID: u, Env: map[string]string{"CLI_TOKEN": "secret-" + u}})
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, c.ID)
	}
	binding := core.CLIAuthBinding{ProviderID: "p", Mode: "user"}
	runs := []core.Run{authRun(t, m, "one", ""), authRun(t, m, "two", "")}
	var wg sync.WaitGroup
	for i, r := range runs {
		wg.Add(1)
		go func(i int, r core.Run) {
			defer wg.Done()
			v, e := m.ResolveCLIAuth(ctx, "a", r.ID, binding)
			if e != nil || v.Env["CLI_TOKEN"] != "secret-"+[]string{"one", "two"}[i] {
				t.Errorf("identity mixup %v", e)
			}
		}(i, r)
	}
	wg.Wait()
	group := authRun(t, m, "one", "group")
	if _, e = m.ResolveCLIAuth(ctx, "a", group.ID, binding); core.AsError(e).Code != "CLI_PRIVATE_CONTEXT_REQUIRED" {
		t.Fatal(e)
	}
	other := "two"
	if _, e = m.RevokeCLIConnection(ctx, core.Principal{TenantID: "a", SubjectType: "application", UserID: &other}, ids[0]); e == nil {
		t.Fatal("wrong user revoke")
	}
	if _, e = m.RevokeCLIConnection(ctx, admin, ids[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = m.ResolveCLIAuth(ctx, "a", runs[0].ID, binding); e == nil {
		t.Fatal("revoked allowed")
	}
}

type authTransport func(*http.Request) (*http.Response, error)

func (f authTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCLIAuthOAuthV3PKCEWrongIdentityReplayAndConcurrentRefresh(t *testing.T) {
	m, admin := authManager(t)
	ctx := context.Background()
	t.Setenv("APP_SECRET", "fixture-app-secret")
	_, e := m.CreateCLIAuthProvider(ctx, admin, core.CLIAuthProvider{ID: "oauth", Kind: "feishu_oauth", FeishuBindingID: "feishu", Scopes: []string{"offline_access"}})
	if e != nil {
		t.Fatal(e)
	}
	owner := core.FeishuUserID("app", "open-one")
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "app", UserID: &owner}
	var refreshes atomic.Int32
	var returnedUser atomic.Value
	returnedUser.Store("wrong-account")
	var challenge string
	m.CLIAuthHTTP = &http.Client{Transport: authTransport(func(r *http.Request) (*http.Response, error) {
		body := ""
		switch r.URL.Path {
		case "/oauth/v3/token":
			if r.URL.Host != "accounts.feishu.cn" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Error("wrong token contract")
			}
			if e := r.ParseForm(); e != nil {
				t.Error(e)
			}
			if r.Form.Get("client_id") != "app" || r.Form.Get("client_secret") != "fixture-app-secret" {
				t.Error("missing OAuth app identity")
			}
			if r.Form.Get("grant_type") == "authorization_code" {
				sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
				if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
					t.Error("PKCE mismatch")
				}
				body = `{"code":0,"access_token":"fixture-short-token","expires_in":1,"refresh_token":"fixture-refresh","refresh_token_expires_in":3600}`
			} else {
				refreshes.Add(1)
				time.Sleep(30 * time.Millisecond)
				if r.Form.Get("refresh_token") != "fixture-refresh" {
					t.Error("rotating refresh token reused")
				}
				body = `{"code":0,"access_token":"fixture-refreshed-token","expires_in":7200,"refresh_token":"fixture-refresh-rotated","refresh_token_expires_in":3600}`
			}
		case "/open-apis/authen/v1/user_info":
			body = fmt.Sprintf(`{"code":0,"data":{"open_id":%q}}`, returnedUser.Load())
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			body = `{}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	start := func() string {
		session, e := m.UserCLIAuthSession(ctx, p, "oauth")
		if e != nil {
			t.Fatal(e)
		}
		u, _ := url.Parse(session.ConnectURL)
		location, e := m.BeginCLIAuth(ctx, session.ID, u.Query().Get("token"))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = m.BeginCLIAuth(ctx, session.ID, u.Query().Get("token")); e == nil {
			t.Fatal("connect replay")
		}
		u, _ = url.Parse(location)
		challenge = u.Query().Get("code_challenge")
		if len(challenge) < 40 || u.Query().Get("redirect_uri") != "https://auth.example/connect/v1/callback" {
			t.Fatal("invalid authorization URL")
		}
		return u.Query().Get("state")
	}
	state := start()
	if e = m.CompleteCLIAuth(ctx, state, "code"); core.AsError(e).Code != "CLI_OAUTH_IDENTITY_MISMATCH" {
		t.Fatal(e)
	}
	if e = m.CompleteCLIAuth(ctx, state, "code"); e == nil {
		t.Fatal("callback replay")
	}
	returnedUser.Store("open-one")
	state = start()
	if e = m.CompleteCLIAuth(ctx, state, "code"); e != nil {
		t.Fatal(e)
	}
	r := authRun(t, m, owner, "")
	var wg sync.WaitGroup
	refreshCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := m.ResolveCLIAuth(refreshCtx, "a", r.ID, core.CLIAuthBinding{ProviderID: "oauth", Mode: "user"})
			if e != nil || v.Env["LARKSUITE_CLI_USER_ACCESS_TOKEN"] != "fixture-refreshed-token" {
				t.Errorf("refresh failed: %v", e)
			}
		}()
	}
	wg.Wait()
	if refreshes.Load() != 1 {
		t.Fatalf("refresh exchanged %d times", refreshes.Load())
	}
	c, cipher, e := m.Store.UserCLIConnection(ctx, "a", "oauth", owner)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(c)
	if bytes.Contains(cipher, []byte("fixture")) || bytes.Contains(raw, []byte("fixture")) {
		t.Fatal("token leaked into public record or plaintext storage")
	}
}
func TestCLIAuthMissingPrivateConnectionReturnsLinkAndRevokedSessionCannotReturn(t *testing.T) {
	m, p := authManager(t)
	ctx := context.Background()
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "oauth", Kind: "feishu_oauth", FeishuBindingID: "feishu"})
	if e != nil {
		t.Fatal(e)
	}
	user := core.FeishuUserID("app", "person")
	r := authRun(t, m, user, "private")
	_, e = m.ResolveCLIAuth(ctx, "a", r.ID, core.CLIAuthBinding{ProviderID: "oauth", Mode: "user"})
	if !strings.Contains(core.AsError(e).Message, "https://auth.example/connect/v1/sessions/") {
		t.Fatal("first-use authorization link missing", e)
	}
	c, _, e := m.Store.UserCLIConnection(ctx, "a", "oauth", user)
	if e != nil {
		t.Fatal(e)
	}
	session, e := m.CreateCLIAuthSession(ctx, p, c.ID)
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse(session.ConnectURL)
	location, e := m.BeginCLIAuth(ctx, session.ID, u.Query().Get("token"))
	if e != nil {
		t.Fatal(e)
	}
	stateURL, _ := url.Parse(location)
	if _, e = m.RevokeCLIConnection(ctx, p, c.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = m.CreateCLIAuthSession(ctx, p, c.ID); e != nil {
		t.Fatal("explicit admin renewal failed", e)
	}
	if e = m.CompleteCLIAuth(ctx, stateURL.Query().Get("state"), "old-code"); core.AsError(e).Code != "CLI_AUTH_SESSION_INVALID" {
		t.Fatal("revoked session generation accepted", e)
	}
}
func TestCLIAuthIdempotencyDoesNotPersistCredentials(t *testing.T) {
	m, p := authManager(t)
	ctx := context.Background()
	v := core.CLIAuthProvider{ID: "p", Kind: "static_env"}
	if _, e := m.CreateCLIAuthProvider(ctx, p, v, "provider"); e != nil {
		t.Fatal(e)
	}
	if _, e := m.CreateCLIAuthProvider(ctx, p, v, "provider"); e != nil {
		t.Fatal(e)
	}
	in := core.CreateCLIConnection{ProviderID: "p", Mode: "project", Env: map[string]string{"CLI_TOKEN": "private-fixture-token"}}
	a, e := m.CreateCLIConnection(ctx, p, in, "connection")
	if e != nil {
		t.Fatal(e)
	}
	b, e := m.CreateCLIConnection(ctx, p, in, "connection")
	if e != nil || a.ID != b.ID {
		t.Fatal("creation replay diverged", e)
	}
	in.Env["CLI_TOKEN"] = "different"
	if _, e = m.CreateCLIConnection(ctx, p, in, "connection"); core.AsError(e).Code != "IDEMPOTENCY_CONFLICT" {
		t.Fatal(e)
	}
	a, e = m.RevokeCLIConnection(ctx, p, a.ID, "revoke")
	if e != nil {
		t.Fatal(e)
	}
	b, e = m.RevokeCLIConnection(ctx, p, a.ID, "revoke")
	if e != nil || a.Status != b.Status {
		t.Fatal(e)
	}
	_, cipher, e := m.Store.GetCLIConnection(ctx, "a", a.ID)
	if e != nil || bytes.Contains(cipher, []byte("private-fixture-token")) {
		t.Fatal(e)
	}
}
func TestCLIAuthStaticUserCanExplicitlyRenewAfterRevocation(t *testing.T) {
	m, p := authManager(t)
	ctx := context.Background()
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "p", Kind: "static_env"})
	if e != nil {
		t.Fatal(e)
	}
	in := core.CreateCLIConnection{ProviderID: "p", Mode: "user", UserID: "one", Env: map[string]string{"CLI_TOKEN": "first"}}
	c, e := m.CreateCLIConnection(ctx, p, in, "first")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = m.RevokeCLIConnection(ctx, p, c.ID, "revoke"); e != nil {
		t.Fatal(e)
	}
	in.Env["CLI_TOKEN"] = "renewed"
	renewed, e := m.CreateCLIConnection(ctx, p, in, "renew")
	if e != nil || renewed.ID != c.ID {
		t.Fatal("renewal failed", e)
	}
	r := authRun(t, m, "one", "")
	material, e := m.ResolveCLIAuth(ctx, "a", r.ID, core.CLIAuthBinding{ProviderID: "p", Mode: "user"})
	if e != nil || material.Env["CLI_TOKEN"] != "renewed" {
		t.Fatal(e)
	}
}
