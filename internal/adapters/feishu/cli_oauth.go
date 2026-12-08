package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type PersonalCLI struct {
	Manager   *Manager
	Scopes    string
	oauthBase string
}

var errFeishuCLIIdentityMismatch = errors.New("完成授权的飞书账号和消息发送人不一致")

type feishuCLIIdentity struct {
	OpenID string `json:"open_id,omitempty"`
	Name   string `json:"name,omitempty"`
}

type feishuCLIToken struct {
	feishuCLIIdentity
	AppID     string    `json:"app_id"`
	Access    string    `json:"access_token"`
	Refresh   string    `json:"refresh_token,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	RefreshAt time.Time `json:"refresh_expires_at,omitempty"`
	Scopes    []string  `json:"scopes,omitempty"`
}

type feishuOAuthResponse struct {
	Code      int     `json:"code"`
	Error     string  `json:"error"`
	Access    string  `json:"access_token"`
	Refresh   string  `json:"refresh_token"`
	ExpiresIn int64   `json:"expires_in"`
	RefreshIn int64   `json:"refresh_token_expires_in"`
	TokenType string  `json:"token_type"`
	Scope     *string `json:"scope"`
}

func (p PersonalCLI) AuthorizeToken(ctx context.Context, principal domain.Principal, prompt func(application.CLIAuthNotice) error) ([]byte, string, error) {
	cfg, secret, err := p.Manager.cliAuthBinding(ctx, principal)
	if err != nil {
		return nil, "", err
	}
	scopes := p.requestedScopes()
	form := url.Values{"client_id": {cfg.AppID}, "scope": {strings.Join(scopes, " ")}}
	var device struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURL string `json:"verification_uri"`
		CompleteURL     string `json:"verification_uri_complete"`
		Expires         int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	status, err := p.oauthRequest(ctx, "/oauth/v1/device_authorization", "application/x-www-form-urlencoded",
		form.Encode(), cfg.AppID, secret, &device)
	if err != nil || status != http.StatusOK || device.DeviceCode == "" || device.Expires < 1 || device.Expires > 1800 {
		return nil, "", errors.New("飞书未返回有效的授权入口，请检查应用的用户权限和发布状态")
	}
	link, code := device.CompleteURL, ""
	if link == "" {
		link, code = device.VerificationURL, device.UserCode
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" ||
		!(parsed.Hostname() == "feishu.cn" || strings.HasSuffix(parsed.Hostname(), ".feishu.cn")) {
		return nil, "", errors.New("飞书返回了无效的授权链接")
	}
	work, cancel := context.WithTimeout(ctx, time.Duration(device.Expires)*time.Second)
	defer cancel()
	if err := prompt(application.CLIAuthNotice{Text: "请打开飞书授权页面确认个人权限。", URL: link, Code: code}); err != nil {
		return nil, "", errors.New("授权链接发送失败")
	}

	form = url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {device.DeviceCode},
		"client_id": {cfg.AppID}, "client_secret": {secret},
	}
	delay := 5 * time.Second
	if device.Interval > 0 && device.Interval <= 60 {
		delay = time.Duration(device.Interval) * time.Second
	}
	for {
		timer := time.NewTimer(delay)
		select {
		case <-work.Done():
			timer.Stop()
			return nil, "", errors.New("飞书授权入口已过期")
		case <-timer.C:
		}
		var result feishuOAuthResponse
		status, err := p.oauthRequest(work, "/oauth/v3/token", "application/x-www-form-urlencoded", form.Encode(), "", "", &result)
		if err != nil || status == http.StatusTooManyRequests || status >= 500 {
			if status == http.StatusTooManyRequests {
				delay = min(delay+5*time.Second, time.Minute)
			}
			continue
		}
		switch result.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			delay = min(delay+5*time.Second, time.Minute)
			continue
		case "access_denied":
			return nil, "", errors.New("飞书回报授权被拒绝")
		case "expired_token", "invalid_grant":
			return nil, "", errors.New("飞书授权入口已过期")
		}
		token, err := result.token(cfg.AppID, status)
		if err != nil {
			return nil, "", err
		}
		token.feishuCLIIdentity, err = p.verifyUser(work, token.Access, principal.User)
		if err != nil {
			return nil, "", err
		}
		var notes []string
		var missing []string
		for _, scope := range scopes {
			if scope != "offline_access" && !slices.Contains(token.Scopes, scope) {
				missing = append(missing, scope)
			}
		}
		if len(missing) != 0 {
			notes = append(notes, " 部分权限未获授予："+strings.Join(missing, "、")+"。")
		}
		if token.Refresh == "" {
			notes = append(notes, " 飞书此次未签发刷新凭证，到期时会重新邀请授权。")
		}
		data, err := json.Marshal(token)
		return data, strings.Join(notes, ""), err
	}
}

func (p PersonalCLI) ResolveToken(ctx context.Context, principal domain.Principal, data []byte) (application.CLICredentials, []byte, error) {
	cfg, secret, err := p.Manager.cliAuthBinding(ctx, principal)
	if err != nil {
		return application.CLICredentials{}, nil, err
	}
	token, err := parseFeishuCLIToken(principal, data)
	if err != nil {
		return application.CLICredentials{}, nil, err
	}
	var identity feishuCLIIdentity
	refreshed := false
	verifyErr := application.ErrCLIAuthRequired
	if time.Now().Before(token.ExpiresAt) {
		identity, verifyErr = p.verifyUser(ctx, token.Access, principal.User)
	}
	if errors.Is(verifyErr, application.ErrCLIAuthRequired) {
		if token.Refresh == "" || !time.Now().Before(token.RefreshAt) {
			return application.CLICredentials{}, nil, application.ErrCLIAuthRequired
		}
		body, _ := json.Marshal(map[string]string{
			"grant_type": "refresh_token", "client_id": cfg.AppID, "client_secret": secret, "refresh_token": token.Refresh,
		})
		var result feishuOAuthResponse
		status, err := p.oauthRequest(ctx, "/oauth/v3/token", "application/json", string(body), "", "", &result)
		clear(body)
		if err != nil || status == http.StatusTooManyRequests || status >= 500 {
			return application.CLICredentials{}, nil, errors.New("飞书凭证刷新暂时不可用")
		}
		if result.Error == "invalid_grant" || result.Error == "expired_token" || result.Code == 20037 || result.Code == 20073 {
			return application.CLICredentials{}, nil, application.ErrCLIAuthRequired
		}
		next, err := result.token(cfg.AppID, status)
		if err != nil {
			return application.CLICredentials{}, nil, err
		}
		if result.Scope == nil {
			next.Scopes = token.Scopes
		}
		next.feishuCLIIdentity = token.feishuCLIIdentity
		token = next
		refreshed = true
		identity, verifyErr = p.verifyUser(ctx, token.Access, principal.User)
	}
	if errors.Is(verifyErr, errFeishuCLIIdentityMismatch) {
		return application.CLICredentials{}, nil, verifyErr
	}
	identityChanged := verifyErr == nil && token.feishuCLIIdentity != identity
	if verifyErr == nil {
		token.feishuCLIIdentity = identity
	}
	var updated []byte
	if refreshed || identityChanged {
		updated, err = json.Marshal(token)
		if err != nil {
			return application.CLICredentials{}, nil, err
		}
	}
	if verifyErr != nil {
		// Keep the rotated grant if verification encountered a transient error.
		// Reusing the previous refresh token would permanently lose the session.
		return application.CLICredentials{}, updated, verifyErr
	}
	return application.CLICredentials{Env: map[string]string{
		// The official env provider limits identity to user when only a UAT is
		// supplied. Arguments enforces user mode on the business command too.
		"LARKSUITE_CLI_APP_ID":            cfg.AppID,
		"LARKSUITE_CLI_USER_ACCESS_TOKEN": token.Access,
	}}, updated, nil
}

// AccountMetadata projects verified identity and lifetime information from the
// decrypted grant.
func (p PersonalCLI) AccountMetadata(principal domain.Principal, data []byte) (domain.CLIAccountMetadata, error) {
	token, err := parseFeishuCLIToken(principal, data)
	if err != nil {
		return domain.CLIAccountMetadata{}, err
	}
	metadata := domain.CLIAccountMetadata{
		ProviderAccountID: token.OpenID,
		DisplayName:       token.Name,
		Issuer:            token.AppID,
		Scopes:            token.Scopes,
		ExpiresAt:         &token.ExpiresAt,
	}
	if token.Refresh != "" && !token.RefreshAt.IsZero() {
		metadata.RefreshExpiresAt = &token.RefreshAt
		metadata.RefreshAvailable = true
	}
	return metadata, nil
}

func parseFeishuCLIToken(principal domain.Principal, data []byte) (feishuCLIToken, error) {
	var token feishuCLIToken
	if json.Unmarshal(data, &token) != nil || token.AppID == "" || token.AppID != principal.UserIssuer ||
		token.Access == "" || token.ExpiresAt.IsZero() || token.OpenID == "" || token.OpenID != principal.User {
		return feishuCLIToken{}, application.ErrCLIAuthRequired
	}
	return token, nil
}

func (r feishuOAuthResponse) token(appID string, status int) (feishuCLIToken, error) {
	if status != http.StatusOK || r.Code != 0 || r.Error != "" || r.Access == "" || r.ExpiresIn < 1 ||
		len(r.Access) > 16384 || len(r.Refresh) > 16384 || !strings.EqualFold(r.TokenType, "Bearer") {
		return feishuCLIToken{}, errors.New("飞书未签发可用的 OAuth 访问凭证")
	}
	now := time.Now()
	token := feishuCLIToken{AppID: appID, Access: r.Access, ExpiresAt: now.Add(time.Duration(min(r.ExpiresIn, 86400)) * time.Second)}
	if r.Scope != nil {
		token.Scopes = strings.Fields(*r.Scope)
	}
	if r.Refresh != "" && r.RefreshIn > 0 {
		token.Refresh = r.Refresh
		token.RefreshAt = now.Add(time.Duration(min(r.RefreshIn, 366*86400)) * time.Second)
	}
	return token, nil
}

func (p PersonalCLI) verifyUser(ctx context.Context, access, expected string) (feishuCLIIdentity, error) {
	resp, err := p.Manager.request(ctx, http.MethodGet, "/open-apis/authen/v1/user_info", access, nil)
	if err != nil {
		return feishuCLIIdentity{}, errors.New("飞书个人身份检查暂时不可用")
	}
	defer resp.Body.Close()
	var result struct {
		Code *int              `json:"code"`
		Data feishuCLIIdentity `json:"data"`
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return feishuCLIIdentity{}, application.ErrCLIAuthRequired
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || result.Code == nil {
		return feishuCLIIdentity{}, errors.New("飞书个人身份检查暂时不可用")
	}
	switch *result.Code {
	case 99991663, 99991668:
		return feishuCLIIdentity{}, application.ErrCLIAuthRequired
	}
	if resp.StatusCode != http.StatusOK || *result.Code != 0 || result.Data.OpenID == "" {
		return feishuCLIIdentity{}, errors.New("飞书个人身份检查暂时不可用")
	}
	if result.Data.OpenID != expected {
		return feishuCLIIdentity{}, errFeishuCLIIdentityMismatch
	}
	return result.Data, nil
}

func (p PersonalCLI) requestedScopes() []string {
	scopes := strings.Fields(strings.ReplaceAll(p.Scopes, ",", " "))
	if len(scopes) == 0 {
		scopes = []string{"docx:document:create", "docx:document:readonly"}
	}
	if !slices.Contains(scopes, "offline_access") {
		scopes = append(scopes, "offline_access")
	}
	return scopes
}

func (p PersonalCLI) oauthRequest(ctx context.Context, path, contentType, body, id, secret string, out any) (int, error) {
	base := p.oauthBase
	if base == "" {
		base = "https://accounts.feishu.cn"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", contentType)
	if id != "" {
		req.SetBasicAuth(id, secret)
	}
	res, err := p.Manager.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}
