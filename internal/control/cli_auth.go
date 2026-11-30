package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var authID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$`)
var authEnv = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,95}$`)

func safeAuthEnv(s string) bool {
	return authEnv.MatchString(s) && s != "HOME" && s != "PATH" && s != "TMPDIR" && s != "TMP" && s != "TEMP" && s != "ENV" && s != "BASH_ENV" && s != "NODE_OPTIONS" && !strings.HasPrefix(s, "XDG_") && !strings.HasPrefix(s, "LD_") && !strings.HasPrefix(s, "DYLD_") && !strings.HasPrefix(s, "CCLOW_") && !strings.HasPrefix(s, "PYTHON")
}
func (m *Manager) CreateCLIAuthProvider(ctx context.Context, p core.Principal, v core.CLIAuthProvider, keys ...string) (core.CLIAuthProvider, error) {
	if !p.IsAdmin() {
		return v, core.Forbidden()
	}
	if !authID.MatchString(v.ID) || len(v.Label) > 256 {
		return v, core.Invalid("INVALID_CLI_PROVIDER", "invalid provider ID or label")
	}
	switch v.Kind {
	case "static_env", "unsupported":
	case "cli_profile":
		if len(v.LoginCommand) == 0 || len(v.StatusCommand) == 0 || len(v.LogoutCommand) == 0 {
			return v, core.Invalid("INVALID_CLI_PROVIDER", "profile provider requires login, status and logout argv")
		}
		for _, cmd := range [][]string{v.LoginCommand, v.StatusCommand, v.LogoutCommand} {
			if len(cmd) > 64 || !filepath.IsAbs(cmd[0]) {
				return v, core.Invalid("INVALID_CLI_PROVIDER", "commands require absolute executable paths")
			}
			for _, a := range cmd {
				if len(a) > 8192 || strings.ContainsRune(a, 0) {
					return v, core.Invalid("INVALID_CLI_PROVIDER", "invalid command argument")
				}
			}
		}
		if v.ProfileEnv != "" && !safeAuthEnv(v.ProfileEnv) {
			return v, core.Invalid("INVALID_CLI_PROVIDER", "reserved profile environment name")
		}
	case "feishu_oauth":
		if _, e := m.feishuAuthConfig(ctx, p.TenantID, v); e != nil {
			return v, e
		}
		if v.TokenEnv == "" {
			v.TokenEnv = "LARKSUITE_CLI_USER_ACCESS_TOKEN"
		}
		if v.AppIDEnv == "" {
			v.AppIDEnv = "LARKSUITE_CLI_APP_ID"
		}
		if !safeAuthEnv(v.TokenEnv) || !safeAuthEnv(v.AppIDEnv) || v.TokenEnv == v.AppIDEnv {
			return v, core.Invalid("INVALID_CLI_PROVIDER", "invalid token environment names")
		}
		if len(v.Scopes) > 128 {
			return v, core.Invalid("INVALID_CLI_PROVIDER", "too many OAuth scopes")
		}
		for _, scope := range v.Scopes {
			if len(scope) > 256 || strings.ContainsAny(scope, " \r\n\t\x00") {
				return v, core.Invalid("INVALID_CLI_PROVIDER", "invalid OAuth scope")
			}
		}
	default:
		return v, core.Invalid("INVALID_CLI_PROVIDER", "unsupported authorization provider kind")
	}
	if len(keys) > 0 {
		return m.Store.CreateCLIAuthProviderKey(ctx, p, v, keys[0])
	}
	e := m.Store.CreateCLIAuthProvider(ctx, p.TenantID, v)
	return v, e
}
func authUser(p core.Principal) (string, error) {
	if p.SubjectType != "application" || p.UserID == nil || *p.UserID == "" {
		return "", core.Forbidden()
	}
	return *p.UserID, nil
}
func ownCLIConnection(p core.Principal, c core.CLIConnection) error {
	if p.TenantID != c.TenantID {
		return core.NotFound()
	}
	if p.IsAdmin() {
		return nil
	}
	user, e := authUser(p)
	if e != nil || c.Mode != "user" || c.UserID != user {
		return core.NotFound()
	}
	return nil
}
func (m *Manager) ListCLIConnections(ctx context.Context, p core.Principal) ([]core.CLIConnection, error) {
	user := ""
	if !p.IsAdmin() {
		var e error
		user, e = authUser(p)
		if e != nil {
			return nil, e
		}
	}
	return m.Store.ListCLIConnections(ctx, p.TenantID, user)
}

type cliAuthPrivate struct {
	Env              map[string]string `json:"env,omitempty"`
	AccessToken      string            `json:"access_token,omitempty"`
	RefreshToken     string            `json:"refresh_token,omitempty"`
	RefreshExpiresAt time.Time         `json:"refresh_expires_at,omitempty"`
	OpenID           string            `json:"open_id,omitempty"`
}

func (m *Manager) sealCLI(c core.CLIConnection, v cliAuthPrivate) ([]byte, error) {
	if m.Vault == nil {
		return nil, core.Invalid("MASTER_KEY_REQUIRED", "CLI authorization requires configured master key")
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return m.Vault.Seal(c.TenantID, c.ID, c.Version, "cli-auth", raw)
}
func (m *Manager) openCLI(c core.CLIConnection, cipher []byte) (v cliAuthPrivate, e error) {
	if m.Vault == nil {
		return v, core.Invalid("MASTER_KEY_REQUIRED", "CLI authorization requires configured master key")
	}
	raw, e := m.Vault.Open(c.TenantID, c.ID, c.Version, "cli-auth", cipher)
	if e != nil {
		return v, e
	}
	e = json.Unmarshal(raw, &v)
	return
}
func (m *Manager) CreateCLIConnection(ctx context.Context, p core.Principal, in core.CreateCLIConnection, keys ...string) (c core.CLIConnection, e error) {
	if !p.IsAdmin() {
		in.UserID, e = authUser(p)
		if e != nil {
			return c, e
		}
		in.Mode = "user"
	}
	if (in.Mode != "user" && in.Mode != "project") || (in.Mode == "user" && (in.UserID == "" || len(in.UserID) > 512)) || (in.Mode == "project" && in.UserID != "") || len(in.Label) > 256 {
		return c, core.Invalid("INVALID_CLI_CONNECTION", "invalid account ownership")
	}
	provider, e := m.Store.GetCLIAuthProvider(ctx, p.TenantID, in.ProviderID)
	if e != nil {
		return c, e
	}
	if provider.Kind != "static_env" && len(in.Env) > 0 {
		return c, core.Invalid("INVALID_CLI_CONNECTION", "env is only accepted for static authorization")
	}
	if provider.Kind == "static_env" && (len(in.Env) == 0 || len(in.Env) > 64) {
		return c, core.Invalid("INVALID_CLI_CONNECTION", "static authorization requires 1 to 64 environment values")
	}
	for k, v := range in.Env {
		if !safeAuthEnv(k) || v == "" || len(v) > 16384 || strings.ContainsRune(v, 0) {
			return c, core.Invalid("INVALID_CLI_ENV", "invalid or reserved environment value")
		}
	}
	c = core.CLIConnection{ID: core.NewID("cliconn"), TenantID: p.TenantID, ProviderID: in.ProviderID, Mode: in.Mode, UserID: in.UserID, Label: in.Label, Status: "pending", Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if provider.Kind == "static_env" {
		c.Status = "active"
	}
	if provider.Kind == "static_env" && in.Mode == "user" {
		if previous, _, pe := m.Store.UserCLIConnection(ctx, p.TenantID, in.ProviderID, in.UserID); pe == nil && previous.Status == "revoked" {
			c.ID = previous.ID
			c.CreatedAt = previous.CreatedAt
			c.Version = previous.Version + 1
		}
	}

	if provider.Kind == "unsupported" {
		c.Status = "unsupported"
	}
	cipher, e := m.sealCLI(c, cliAuthPrivate{Env: in.Env})
	if e != nil {
		return c, e
	}
	if len(keys) > 0 {
		raw, _ := json.Marshal(in)
		sum := sha256.Sum256(raw)
		return m.Store.CreateCLIConnectionKey(ctx, p, c, cipher, keys[0], sum[:])
	}
	e = m.Store.CreateCLIConnection(ctx, c, cipher)
	return
}
func (m *Manager) RevokeCLIConnection(ctx context.Context, p core.Principal, id string, keys ...string) (core.CLIConnection, error) {
	fn := func(c *core.CLIConnection, cipher []byte) ([]byte, error) {
		if e := ownCLIConnection(p, *c); e != nil {
			return nil, e
		}
		c.Status = "revoked"
		c.ExpiresAt = nil
		c.Version++
		return m.sealCLI(*c, cliAuthPrivate{})
	}
	if len(keys) > 0 {
		return m.Store.UpdateCLIConnectionKey(ctx, p, id, keys[0], fn)
	}
	return m.Store.UpdateCLIConnection(ctx, p.TenantID, id, fn)
}
func (m *Manager) profilePath(tenant, id string) (string, error) {
	root, e := m.DataRoot()
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return "", e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256([]byte(tenant + "\x00" + id))
	path := filepath.Join(root, "cli-auth-profiles", hex.EncodeToString(sum[:]))
	if e = os.MkdirAll(path, 0700); e != nil {
		return "", e
	}
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil || resolved != path {
		return "", core.Invalid("INVALID_CLI_PROFILE", "authorization profile must not use symlinks")
	}
	return path, nil
}
func authRequired() error {
	return &core.Error{Code: "CLI_AUTH_REQUIRED", Message: "CLI 需要当前用户授权，请在私聊中完成个人授权后重试。", HTTPStatus: 409, Stage: "credentials"}
}
func (m *Manager) ResolveCLIAuth(ctx context.Context, tenant, runID string, b core.CLIAuthBinding) (material core.CLIAuthMaterial, e error) {
	if e = b.Validate(); e != nil {
		return
	}
	enabled, e := m.Store.TenantEnabled(ctx, tenant)
	if e != nil || !enabled {
		return material, core.Forbidden()
	}
	r, e := m.Store.GetRun(ctx, tenant, runID)
	if e != nil {
		return material, e
	}
	var c core.CLIConnection
	if b.Mode == "user" {
		if !r.PersonalCredentialsAllowed() {
			return material, &core.Error{Code: "CLI_PRIVATE_CONTEXT_REQUIRED", Message: "个人账号工具只能在私聊中使用。请私聊机器人后重试，群聊不会加载个人授权或个人数据。", HTTPStatus: 403, Stage: "credentials"}
		}
		c, _, e = m.Store.UserCLIConnection(ctx, tenant, b.ProviderID, *r.InitiatedBy.UserID)
	} else {
		c, _, e = m.Store.GetCLIConnection(ctx, tenant, b.ConnectionID)
	}
	if e != nil {
		if b.Mode == "user" {
			if provider, pe := m.Store.GetCLIAuthProvider(ctx, tenant, b.ProviderID); pe == nil && provider.Kind == "feishu_oauth" {
				if session, se := m.UserCLIAuthSession(ctx, r.InitiatedBy, b.ProviderID); se == nil {
					return material, authLinkRequired(session)
				}
			}
		}
		return material, authRequired()
	}
	if c.ProviderID != b.ProviderID || c.Mode != b.Mode {
		return material, authRequired()
	}
	provider, e := m.Store.GetCLIAuthProvider(ctx, tenant, b.ProviderID)
	if e != nil {
		return material, e
	}
	if provider.Kind == "feishu_oauth" && c.Status == "active" {
		ctx, e = m.prepareOAuthCall(ctx, tenant, provider)
		if e != nil {
			return material, e
		}
	}
	_, e = m.Store.UpdateCLIConnection(ctx, tenant, c.ID, func(c *core.CLIConnection, cipher []byte) ([]byte, error) {
		if c.Status != "active" {
			return nil, authRequired()
		}
		private, e := m.openCLI(*c, cipher)
		if e != nil {
			return nil, e
		}
		switch provider.Kind {
		case "static_env":
			material.Env = private.Env
		case "cli_profile":
			material.Profile, e = m.profilePath(tenant, c.ID)
			material.ProfileEnv = provider.ProfileEnv
		case "feishu_oauth":
			if c.ExpiresAt == nil || time.Until(*c.ExpiresAt) < time.Minute {
				if private.RefreshToken == "" || (!private.RefreshExpiresAt.IsZero() && time.Now().After(private.RefreshExpiresAt)) {
					return nil, authRequired()
				}
				private, e = m.refreshCLIAuth(ctx, tenant, provider, private, c)
				if e != nil {
					return nil, e
				}
				c.Version++
				cipher, e = m.sealCLI(*c, private)
				if e != nil {
					return nil, e
				}
			}
			call, e := oauthCall(ctx, tenant, provider.ID)
			if e != nil {
				return nil, e
			}
			material.Env = map[string]string{provider.TokenEnv: private.AccessToken, provider.AppIDEnv: call.config.AppID, "LARKSUITE_CLI_BRAND": "feishu"}
		default:
			return nil, core.Invalid("CLI_AUTH_UNSUPPORTED", "this CLI requires unsupported desktop authorization")
		}
		return cipher, e
	})
	if e != nil && core.AsError(e).Code == "CLI_AUTH_REQUIRED" && b.Mode == "user" && provider.Kind == "feishu_oauth" && c.Status != "revoked" {
		session, se := m.CreateCLIAuthSession(ctx, r.InitiatedBy, c.ID)
		if se == nil {
			e = authLinkRequired(session)
		}
	}
	return
}

func authLinkRequired(session core.CLIAuthSession) error {
	return &core.Error{Code: "CLI_AUTH_REQUIRED", Message: fmt.Sprintf("请在私聊中打开以下链接授权后重试（10 分钟有效）：%s", session.ConnectURL), HTTPStatus: 409, Stage: "credentials"}
}
