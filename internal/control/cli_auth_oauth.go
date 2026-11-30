package control

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const feishuAuthorize = "https://accounts.feishu.cn/open-apis/authen/v1/authorize"
const feishuToken = "https://accounts.feishu.cn/oauth/v3/token"
const feishuUserInfo = "https://open.feishu.cn/open-apis/authen/v1/user_info"

func (m *Manager) feishuAuthConfig(ctx context.Context, tenant string, p core.CLIAuthProvider) (core.FeishuConfig, error) {
	r, e := m.Get(ctx, tenant, "channel-bindings", p.FeishuBindingID)
	if e != nil {
		return core.FeishuConfig{}, e
	}
	var b config.Binding
	if json.Unmarshal(r.Body, &b) != nil || b.Feishu == nil || b.Disabled {
		return core.FeishuConfig{}, core.Invalid("INVALID_CLI_PROVIDER", "active Feishu channel binding required")
	}
	return *b.Feishu, nil
}
func (m *Manager) publicAuthURL() (string, error) {
	var cfg config.Config
	if json.Unmarshal(m.base, &cfg) != nil || cfg.PublicURL == "" {
		return "", core.Invalid("PUBLIC_URL_REQUIRED", "public_url is required for browser authorization")
	}
	u, e := url.Parse(cfg.PublicURL)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return "", core.Invalid("INVALID_PUBLIC_URL", "public_url must be HTTPS or loopback HTTP")
	}
	return strings.TrimRight(cfg.PublicURL, "/"), nil
}
func randomAuthToken() string {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic("random source unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

type cliSessionPrivate struct {
	Version  int64  `json:"version"`
	State    string `json:"state"`
	Verifier string `json:"verifier"`
}

func (m *Manager) CreateCLIAuthSession(ctx context.Context, p core.Principal, id string) (session core.CLIAuthSession, e error) {
	c, _, e := m.Store.GetCLIConnection(ctx, p.TenantID, id)
	if e != nil {
		return
	}
	if e = ownCLIConnection(p, c); e != nil {
		return
	}
	provider, e := m.Store.GetCLIAuthProvider(ctx, p.TenantID, c.ProviderID)
	if e != nil {
		return
	}
	if provider.Kind != "feishu_oauth" {
		return session, core.Invalid("CLI_AUTH_UNSUPPORTED", "browser sessions require Feishu OAuth provider")
	}
	if c.Status == "revoked" {
		c, e = m.Store.UpdateCLIConnection(ctx, p.TenantID, id, func(c *core.CLIConnection, cipher []byte) ([]byte, error) {
			if e := ownCLIConnection(p, *c); e != nil {
				return nil, e
			}
			private, e := m.openCLI(*c, cipher)
			if e != nil {
				return nil, e
			}
			c.Status = "pending"
			c.Version++
			return m.sealCLI(*c, private)
		})
		if e != nil {
			return session, e
		}
	}
	if c.Mode == "user" && !strings.HasPrefix(c.UserID, "feishu:") {
		return session, core.Invalid("CLI_AUTH_IDENTITY_REQUIRED", "Feishu authorization requires the verified Feishu sender identity")
	}
	base, e := m.publicAuthURL()
	if e != nil {
		return
	}
	if m.Vault == nil {
		return session, core.Invalid("MASTER_KEY_REQUIRED", "authorization requires a master key")
	}
	session = core.CLIAuthSession{ID: core.NewID("cliauth"), ConnectionID: id, ExpiresAt: time.Now().UTC().Add(10 * time.Minute)}
	token := randomAuthToken()
	private := cliSessionPrivate{Version: c.Version, State: randomAuthToken(), Verifier: randomAuthToken()}
	raw, _ := json.Marshal(private)
	cipher, e := m.Vault.Seal(p.TenantID, id, 1, "cli-auth-session", raw)
	if e != nil {
		return
	}
	e = m.Store.CreateCLIAuthSession(ctx, p.TenantID, session.ID, id, token, private.State, cipher, session.ExpiresAt)
	session.ConnectURL = base + "/connect/v1/sessions/" + session.ID + "?token=" + url.QueryEscape(token)
	return
}
func (m *Manager) UserCLIAuthSession(ctx context.Context, p core.Principal, providerID string) (core.CLIAuthSession, error) {
	user, e := authUser(p)
	if e != nil {
		return core.CLIAuthSession{}, e
	}
	c, _, e := m.Store.UserCLIConnection(ctx, p.TenantID, providerID, user)
	if e != nil {
		c, e = m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: providerID})
		if e != nil {
			c, _, e = m.Store.UserCLIConnection(ctx, p.TenantID, providerID, user)
		}
	}
	if e != nil {
		return core.CLIAuthSession{}, e
	}

	return m.CreateCLIAuthSession(ctx, p, c.ID)
}
func (m *Manager) sessionPrivate(tenant, connection string, cipher []byte) (s cliSessionPrivate, e error) {
	if m.Vault == nil {
		return s, core.Forbidden()
	}
	raw, e := m.Vault.Open(tenant, connection, 1, "cli-auth-session", cipher)
	if e != nil {
		return
	}
	e = json.Unmarshal(raw, &s)
	return
}
func (m *Manager) BeginCLIAuth(ctx context.Context, id, token string) (string, error) {
	tenant, connection, cipher, e := m.Store.ConsumeCLIAuthSession(ctx, id, token, false)
	if e != nil {
		return "", e
	}
	private, e := m.sessionPrivate(tenant, connection, cipher)
	if e != nil {
		return "", e
	}
	c, _, e := m.Store.GetCLIConnection(ctx, tenant, connection)
	if e != nil || c.Status == "revoked" || c.Version != private.Version {
		return "", authRequired()
	}
	p, e := m.Store.GetCLIAuthProvider(ctx, tenant, c.ProviderID)
	if e != nil {
		return "", e
	}
	f, e := m.feishuAuthConfig(ctx, tenant, p)
	if e != nil {
		return "", e
	}
	base, e := m.publicAuthURL()
	if e != nil {
		return "", e
	}
	challenge := sha256.Sum256([]byte(private.Verifier))
	q := url.Values{"client_id": {f.AppID}, "response_type": {"code"}, "redirect_uri": {base + "/connect/v1/callback"}, "scope": {strings.Join(p.Scopes, " ")}, "state": {private.State}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}}
	return feishuAuthorize + "?" + q.Encode(), nil
}

type cliTokenReply struct {
	Code             int    `json:"code"`
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int64  `json:"expires_in"`
	RefreshExpiresIn int64  `json:"refresh_token_expires_in"`
	Error            string `json:"error"`
}

func (m *Manager) authRequest(ctx context.Context, method, endpoint, token string, body any, out any) error {
	var input io.Reader
	contentType := "application/json"
	if form, ok := body.(url.Values); ok {
		input = strings.NewReader(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	} else if body != nil {
		raw, e := json.Marshal(body)
		if e != nil {
			return e
		}
		input = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, method, endpoint, input)
	if e != nil {
		return e
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{Timeout: 20 * time.Second}
	if m.CLIAuthHTTP != nil {
		client = *m.CLIAuthHTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, e := client.Do(req)
	if e != nil {
		return core.Invalid("CLI_OAUTH_FAILED", "authorization provider request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return core.Invalid("CLI_OAUTH_FAILED", "authorization provider rejected the exchange")
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if e != nil || len(raw) > 64<<10 || json.Unmarshal(raw, out) != nil {
		return core.Invalid("CLI_OAUTH_FAILED", "invalid authorization provider response")
	}
	return nil
}

type cliOAuthCallKey struct{}
type cliOAuthCall struct {
	tenant, provider string
	config           core.FeishuConfig
	secret           string
}

func (m *Manager) prepareOAuthCall(ctx context.Context, tenant string, p core.CLIAuthProvider) (context.Context, error) {
	f, e := m.feishuAuthConfig(ctx, tenant, p)
	if e != nil {
		return ctx, e
	}
	credential, e := secret.Resolve(ctx, m.Secrets, tenant, "channel", f.AppSecretEnv)
	if e != nil {
		return ctx, e
	}
	return context.WithValue(ctx, cliOAuthCallKey{}, cliOAuthCall{tenant: tenant, provider: p.ID, config: f, secret: credential.Value}), nil
}
func oauthCall(ctx context.Context, tenant, provider string) (cliOAuthCall, error) {
	call, ok := ctx.Value(cliOAuthCallKey{}).(cliOAuthCall)
	if !ok || call.tenant != tenant || call.provider != provider {
		return call, core.Invalid("CLI_OAUTH_UNAVAILABLE", "authorization client context unavailable")
	}
	return call, nil
}
func (m *Manager) exchangeCLIAuth(ctx context.Context, tenant string, p core.CLIAuthProvider, fields map[string]string) (cliTokenReply, core.FeishuConfig, error) {
	var token cliTokenReply
	call, e := oauthCall(ctx, tenant, p.ID)
	f := call.config
	if e != nil {
		return token, f, e
	}
	fields["client_id"] = f.AppID
	fields["client_secret"] = call.secret
	form := url.Values{}
	for key, value := range fields {
		form.Set(key, value)
	}
	e = m.authRequest(ctx, "POST", feishuToken, "", form, &token)
	if e != nil {
		return token, f, e
	}
	if token.Code != 0 || token.Error != "" || token.AccessToken == "" || len(token.AccessToken) > 16384 || len(token.RefreshToken) > 16384 || token.ExpiresIn < 1 || token.ExpiresIn > 86400 {
		return token, f, core.Invalid("CLI_OAUTH_FAILED", "authorization provider returned no usable token")
	}
	return token, f, nil
}
func applyCLIToken(private *cliAuthPrivate, c *core.CLIConnection, t cliTokenReply) {
	private.AccessToken = t.AccessToken
	expiry := time.Now().UTC().Add(time.Duration(t.ExpiresIn) * time.Second)
	c.ExpiresAt = &expiry
	if t.RefreshToken != "" {
		private.RefreshToken = t.RefreshToken
		if t.RefreshExpiresIn > 0 && t.RefreshExpiresIn <= 366*86400 {
			private.RefreshExpiresAt = time.Now().UTC().Add(time.Duration(t.RefreshExpiresIn) * time.Second)
		}
	}
	c.Status = "active"
}
func (m *Manager) CompleteCLIAuth(ctx context.Context, state, code string) error {
	if state == "" || code == "" || len(code) > 4096 {
		return core.Invalid("CLI_AUTH_SESSION_INVALID", "authorization code and state required")
	}
	tenant, id, cipher, e := m.Store.ConsumeCLIAuthSession(ctx, "", state, true)
	if e != nil {
		return e
	}
	session, e := m.sessionPrivate(tenant, id, cipher)
	if e != nil {
		return e
	}
	base, e := m.publicAuthURL()
	if e != nil {
		return e
	}
	current, _, e := m.Store.GetCLIConnection(ctx, tenant, id)
	if e != nil {
		return e
	}
	if current.Version != session.Version || current.Status == "revoked" {
		return core.Invalid("CLI_AUTH_SESSION_INVALID", "authorization was revoked or changed after session creation")
	}
	provider, e := m.Store.GetCLIAuthProvider(ctx, tenant, current.ProviderID)
	if e != nil {
		return e
	}
	ctx, e = m.prepareOAuthCall(ctx, tenant, provider)
	if e != nil {
		return e
	}
	_, e = m.Store.UpdateCLIConnection(ctx, tenant, id, func(c *core.CLIConnection, cipher []byte) ([]byte, error) {
		if c.Status == "revoked" || c.Version != session.Version {
			return nil, core.Invalid("CLI_AUTH_SESSION_INVALID", "authorization was revoked or changed after session creation")
		}
		token, f, e := m.exchangeCLIAuth(ctx, tenant, provider, map[string]string{"grant_type": "authorization_code", "code": code, "redirect_uri": base + "/connect/v1/callback", "code_verifier": session.Verifier})
		if e != nil {
			return nil, e
		}
		var user struct {
			Code int `json:"code"`
			Data struct {
				OpenID string `json:"open_id"`
			} `json:"data"`
		}
		if e = m.authRequest(ctx, "GET", feishuUserInfo, token.AccessToken, nil, &user); e != nil {
			return nil, e
		}
		if user.Code != 0 || user.Data.OpenID == "" || (c.Mode == "user" && core.FeishuUserID(f.AppID, user.Data.OpenID) != c.UserID) {
			return nil, core.Invalid("CLI_OAUTH_IDENTITY_MISMATCH", "授权的飞书账号与发起人不一致，请使用发起私聊的账号重新授权。")
		}
		private := cliAuthPrivate{OpenID: user.Data.OpenID}
		applyCLIToken(&private, c, token)
		c.Version++
		return m.sealCLI(*c, private)
	})
	return e
}
func (m *Manager) refreshCLIAuth(ctx context.Context, tenant string, p core.CLIAuthProvider, private cliAuthPrivate, c *core.CLIConnection) (cliAuthPrivate, error) {
	token, _, e := m.exchangeCLIAuth(ctx, tenant, p, map[string]string{"grant_type": "refresh_token", "refresh_token": private.RefreshToken})
	if e != nil {
		return private, authRequired()
	}
	applyCLIToken(&private, c, token)
	return private, nil
}
