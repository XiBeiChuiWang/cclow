package githubcli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const (
	githubHost         = "github.com"
	githubSite         = "https://" + githubHost
	githubAPI          = "https://api.github.com"
	deviceGrant        = "urn:ietf:params:oauth:grant-type:device_code"
	deviceVerification = githubSite + "/login/device"
	refreshAhead       = 2 * time.Minute
	maxOAuthResponse   = 1 << 20
	maxLifetimeSeconds = 366 * 24 * 60 * 60
)

var (
	deviceUserCode = regexp.MustCompile(`^[A-Z0-9]{4}-[A-Z0-9]{4}$`)
	githubLogin    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
)

type oauthOptions struct {
	client    *http.Client
	site, api string
	now       func() time.Time
	wait      func(context.Context, time.Duration) error
}

type oauthCredential struct {
	Version          int       `json:"version"`
	ClientID         string    `json:"client_id"`
	UserID           int64     `json:"github_user_id"`
	Login            string    `json:"github_login"`
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token,omitempty"`
	ExpiresAt        time.Time `json:"expires_at,omitzero"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at,omitzero"`
	Scopes           []string  `json:"scopes,omitempty"`
}

type githubIdentity struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

type deviceResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
	Error           string `json:"error"`
}

type tokenResponse struct {
	AccessToken      string  `json:"access_token"`
	RefreshToken     string  `json:"refresh_token"`
	ExpiresIn        int     `json:"expires_in"`
	RefreshExpiresIn int     `json:"refresh_token_expires_in"`
	TokenType        string  `json:"token_type"`
	Interval         int     `json:"interval"`
	Error            string  `json:"error"`
	Scope            *string `json:"scope"`
}

func (g Personal) options() oauthOptions {
	o := oauthOptions{site: githubSite, api: githubAPI, now: time.Now, wait: waitOAuth}
	o.client = &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if g.oauth == nil {
		return o
	}
	if g.oauth.client != nil {
		o.client = g.oauth.client
	}
	if g.oauth.site != "" {
		o.site = g.oauth.site
	}
	if g.oauth.api != "" {
		o.api = g.oauth.api
	}
	if g.oauth.now != nil {
		o.now = g.oauth.now
	}
	if g.oauth.wait != nil {
		o.wait = g.oauth.wait
	}
	return o
}

// AuthorizeToken completes GitHub device consent without invoking gh or
// reading an operating system credential store. The user-facing note names
// the account verified through GitHub's authenticated user API.
func (g Personal) AuthorizeToken(ctx context.Context, _ domain.Principal, notify func(application.CLIAuthNotice) error) ([]byte, string, error) {
	id, err := g.oauthClientID()
	if err != nil {
		return nil, "", err
	}
	o := g.options()
	var device deviceResponse
	status, err := o.request(ctx, http.MethodPost, o.site+"/login/device/code", url.Values{
		"client_id": {id}, "scope": {"offline_access"},
	}, "", &device)
	if err != nil {
		return nil, "", err
	}
	if device.Error != "" {
		return nil, "", oauthFailure(device.Error)
	}
	if status != http.StatusOK || !safeOpaque(device.DeviceCode, 4096) || !deviceUserCode.MatchString(device.UserCode) ||
		device.VerificationURI != deviceVerification || device.ExpiresIn < 1 || device.ExpiresIn > 3600 {
		return nil, "", errors.New("GitHub 未返回可验证的设备授权信息")
	}
	if notify == nil {
		return nil, "", errors.New("GitHub 设备授权通知不可用")
	}
	work, cancel := context.WithTimeout(ctx, time.Duration(device.ExpiresIn)*time.Second)
	defer cancel()
	if err := notify(application.CLIAuthNotice{Text: "请打开 GitHub 设备授权页面并输入一次性代码。", URL: deviceVerification, Code: device.UserCode}); err != nil {
		return nil, "", err
	}

	interval := max(5, device.Interval)
	for interval <= device.ExpiresIn {
		if err := o.wait(work, time.Duration(interval)*time.Second); err != nil {
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			return nil, "", errors.New("GitHub 设备授权码已过期，请重新授权")
		}
		var response tokenResponse
		status, err = o.request(work, http.MethodPost, o.site+"/login/oauth/access_token", url.Values{
			"client_id": {id}, "device_code": {device.DeviceCode}, "grant_type": {deviceGrant},
		}, "", &response)
		if err != nil {
			return nil, "", err
		}
		switch response.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			interval = max(interval+5, response.Interval)
			continue
		case "":
		default:
			return nil, "", oauthFailure(response.Error)
		}
		if status != http.StatusOK {
			return nil, "", errors.New("GitHub 暂时无法完成设备授权")
		}
		credential := oauthCredential{Version: 1, ClientID: id}
		if err := credential.setTokens(response, o.now()); err != nil {
			return nil, "", err
		}
		who, err := o.identity(work, credential.AccessToken)
		if err != nil {
			return nil, "", err
		}
		credential.UserID, credential.Login = who.ID, who.Login
		note := " 已绑定 GitHub 账号 " + who.Login + "。"
		if credential.RefreshToken == "" {
			note += " GitHub 此次未签发续期凭证，失效后需重新授权。"
		}
		encoded, err := json.Marshal(credential)
		return encoded, note, err
	}
	return nil, "", errors.New("GitHub 设备授权码已过期，请重新授权")
}

// ResolveToken returns only the environment required for the gh process. The
// caller must save any nonempty replacement, even if a post-refresh identity
// check failed temporarily. GitHub rotates both tokens before that check.
func (g Personal) ResolveToken(ctx context.Context, _ domain.Principal, data []byte) (application.CLICredentials, []byte, error) {
	credential, err := g.parseCredential(data)
	if err != nil {
		return application.CLICredentials{}, nil, err
	}
	o := g.options()
	now := o.now()
	canRefresh := safeOpaque(credential.RefreshToken, 4096) && (credential.RefreshExpiresAt.IsZero() || now.Before(credential.RefreshExpiresAt))
	expiring := !credential.ExpiresAt.IsZero() && !now.Add(refreshAhead).Before(credential.ExpiresAt)
	var who githubIdentity
	var replacement []byte
	switch {
	case expiring && canRefresh:
		replacement, err = o.refresh(ctx, &credential)
	case !credential.ExpiresAt.IsZero() && !now.Before(credential.ExpiresAt):
		return application.CLICredentials{}, nil, application.ErrCLIAuthRequired
	default:
		who, err = o.identity(ctx, credential.AccessToken)
		if errors.Is(err, application.ErrCLIAuthRequired) && canRefresh {
			replacement, err = o.refresh(ctx, &credential)
		}
	}
	if err != nil {
		return application.CLICredentials{}, nil, err
	}
	if len(replacement) > 0 {
		who, err = o.identity(ctx, credential.AccessToken)
		if err != nil {
			return application.CLICredentials{}, replacement, err
		}
	}
	if who.ID != credential.UserID {
		return application.CLICredentials{}, nil, application.ErrCLIAuthRequired
	}
	if who.Login != credential.Login {
		credential.Login = who.Login
		replacement, err = json.Marshal(credential)
		if err != nil {
			return application.CLICredentials{}, nil, err
		}
	}
	return application.CLICredentials{Env: map[string]string{"GH_TOKEN": credential.AccessToken}}, replacement, nil
}

// AccountMetadata projects the GitHub identity and lifetime information already
// saved with the encrypted grant.
func (g Personal) AccountMetadata(_ domain.Principal, data []byte) (domain.CLIAccountMetadata, error) {
	credential, err := g.parseCredential(data)
	if err != nil {
		return domain.CLIAccountMetadata{}, err
	}
	metadata := domain.CLIAccountMetadata{
		ProviderAccountID: strconv.FormatInt(credential.UserID, 10),
		Login:             credential.Login,
		Issuer:            githubHost,
		Scopes:            credential.Scopes,
		RefreshAvailable:  safeOpaque(credential.RefreshToken, 4096),
	}
	if !credential.ExpiresAt.IsZero() {
		metadata.ExpiresAt = &credential.ExpiresAt
	}
	if credential.RefreshToken != "" && !credential.RefreshExpiresAt.IsZero() {
		metadata.RefreshExpiresAt = &credential.RefreshExpiresAt
	}
	return metadata, nil
}

func (g Personal) parseCredential(data []byte) (oauthCredential, error) {
	id, err := g.oauthClientID()
	if err != nil {
		return oauthCredential{}, err
	}
	var credential oauthCredential
	if len(data) > maxOAuthResponse || json.Unmarshal(data, &credential) != nil ||
		credential.Version != 1 || credential.ClientID != id || credential.UserID <= 0 ||
		!githubLogin.MatchString(credential.Login) || !safeOpaque(credential.AccessToken, 4096) {
		return oauthCredential{}, application.ErrCLIAuthRequired
	}
	return credential, nil
}

func (g Personal) oauthClientID() (string, error) {
	id := strings.TrimSpace(g.ClientID)
	if id == "" {
		return "", errors.New("GitHub 个人授权尚未配置，请联系管理员设置 GitHub App Client ID")
	}
	if !safeOpaque(id, 256) {
		return "", errors.New("GitHub App Client ID 配置无效，请联系管理员")
	}
	return id, nil
}

func (o oauthOptions) refresh(ctx context.Context, c *oauthCredential) ([]byte, error) {
	var response tokenResponse
	status, err := o.request(ctx, http.MethodPost, o.site+"/login/oauth/access_token", url.Values{
		"client_id": {c.ClientID}, "refresh_token": {c.RefreshToken}, "grant_type": {"refresh_token"},
	}, "", &response)
	if err != nil {
		return nil, err
	}
	if response.Error != "" {
		return nil, oauthFailure(response.Error)
	}
	if status != http.StatusOK {
		return nil, errors.New("GitHub 暂时无法刷新个人授权")
	}
	// A successful refresh must supply a replacement refresh token.
	if response.RefreshToken == "" || response.ExpiresIn < 1 {
		return nil, errors.New("GitHub 未返回完整的续期凭证")
	}
	if err := c.setTokens(response, o.now()); err != nil {
		return nil, err
	}
	return json.Marshal(c)
}

func (c *oauthCredential) setTokens(r tokenResponse, now time.Time) error {
	if !safeOpaque(r.AccessToken, 4096) || !strings.EqualFold(r.TokenType, "bearer") ||
		r.ExpiresIn < 0 || r.ExpiresIn > maxLifetimeSeconds || r.RefreshExpiresIn < 0 || r.RefreshExpiresIn > maxLifetimeSeconds ||
		r.RefreshToken != "" && !safeOpaque(r.RefreshToken, 4096) {
		return errors.New("GitHub 返回了无效的个人授权凭证")
	}
	c.AccessToken, c.RefreshToken = r.AccessToken, r.RefreshToken
	if r.Scope != nil {
		c.Scopes = strings.Fields(strings.ReplaceAll(*r.Scope, ",", " "))
	}
	c.ExpiresAt, c.RefreshExpiresAt = time.Time{}, time.Time{}
	if r.ExpiresIn > 0 {
		c.ExpiresAt = now.UTC().Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	if r.RefreshExpiresIn > 0 {
		c.RefreshExpiresAt = now.UTC().Add(time.Duration(r.RefreshExpiresIn) * time.Second)
	}
	return nil
}

func (o oauthOptions) identity(ctx context.Context, token string) (githubIdentity, error) {
	var user githubIdentity
	status, err := o.request(ctx, http.MethodGet, o.api+"/user", nil, token, &user)
	if err != nil {
		return githubIdentity{}, err
	}
	if status == http.StatusUnauthorized {
		return githubIdentity{}, application.ErrCLIAuthRequired
	}
	if status != http.StatusOK || user.ID <= 0 || !githubLogin.MatchString(user.Login) {
		return githubIdentity{}, errors.New("GitHub 身份检查暂时不可用")
	}
	return user, nil
}

func (o oauthOptions) request(ctx context.Context, method, endpoint string, form url.Values, token string, result any) (int, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return 0, errors.New("GitHub 授权端点不可用")
	}
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	}
	resp, err := o.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("GitHub 授权服务暂时无法连接")
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	if status >= 500 || status == http.StatusTooManyRequests {
		return status, errors.New("GitHub 授权服务暂时不可用")
	}
	// For identity probes the status alone identifies credential rejection.
	if method == http.MethodGet && status != http.StatusOK {
		return status, nil
	}
	if status >= 300 && status < 400 {
		return status, errors.New("GitHub 授权服务返回了意外重定向")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxOAuthResponse+1))
	if err != nil || len(data) > maxOAuthResponse || json.Unmarshal(data, result) != nil {
		return status, errors.New("GitHub 授权服务返回了无法核实的结果")
	}
	return status, nil
}

func oauthFailure(kind string) error {
	switch kind {
	case "bad_refresh_token", "invalid_grant":
		return application.ErrCLIAuthRequired
	case "expired_token", "token_expired", "incorrect_device_code", "bad_verification_code":
		return errors.New("GitHub 设备授权码已失效，请重新授权")
	case "access_denied":
		return errors.New("GitHub 设备授权已取消")
	case "incorrect_client_credentials", "device_flow_disabled", "invalid_client":
		return errors.New("GitHub App 设备授权配置无效，请联系管理员")
	case "unverified_user_email":
		return errors.New("请先验证 GitHub 账号的主邮箱，再重新授权")
	default:
		return errors.New("GitHub 暂时无法完成个人授权")
	}
}

func safeOpaque(s string, limit int) bool {
	if s == "" || len(s) > limit {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool { return r <= 32 || r >= 127 }) < 0
}

func waitOAuth(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
