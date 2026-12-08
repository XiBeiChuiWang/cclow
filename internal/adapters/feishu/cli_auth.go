package feishu

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func (PersonalCLI) Arguments(args []string) ([]string, error) {
	return feishuCLIArguments(args, "user", "个人账号")
}

func feishuCLIArguments(args []string, identity, accountLabel string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("请选择飞书 CLI 的业务命令")
	}
	switch args[0] {
	case "api", "application", "approval", "apps", "attendance", "base", "calendar", "contact", "docs", "drive", "event", "im", "mail", "markdown", "minutes", "note", "okr", "sheets", "slides", "task", "vc", "wiki":
	default:
		return nil, fmt.Errorf("%s只支持飞书业务命令", accountLabel)
	}
	result := make([]string, 0, len(args)+2)
	result = append(result, args[0])
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || arg == "--profile" || strings.HasPrefix(arg, "--profile=") {
			return nil, fmt.Errorf("%s由 cclow 提供，不能切换 CLI Profile", accountLabel)
		}
		if arg == "--as="+identity {
			continue
		}
		if arg == "--as" && i+1 < len(args) && args[i+1] == identity {
			i++
			continue
		}
		if arg == "--as" || strings.HasPrefix(arg, "--as=") {
			return nil, fmt.Errorf("当前绑定使用%s，仅支持 --as %s", accountLabel, identity)
		}
		result = append(result, arg)
	}
	return append(result, "--as", identity), nil
}

func (p PersonalCLI) ResolveServiceCLI(ctx context.Context, tenant, binding string) (application.CLICredentials, error) {
	var credential application.CLICredentials
	m := p.Manager
	resource, err := m.store.GetResource(ctx, tenant, "feishu", binding, 0)
	if err != nil || !resource.Enabled {
		return credential, fmt.Errorf("%w: 飞书机器人入口已停用或不可用", application.ErrCLIAuthRequired)
	}
	cfg, err := decodeConfig(resource)
	if err != nil {
		return credential, err
	}
	var secret string
	if reader, ok := m.secrets.(interface {
		SecretForResource(context.Context, domain.Resource, string) (string, error)
	}); ok {
		secret, err = reader.SecretForResource(ctx, resource, cfg.Secret)
	} else {
		secret, err = m.secret(ctx, tenant, cfg.Secret)
	}
	if err != nil || secret == "" {
		return credential, errors.New("飞书应用密钥不可用")
	}
	token, err := m.tenantToken(ctx, cfg, secret)
	if err != nil {
		return credential, err
	}
	return application.CLICredentials{
		Env: map[string]string{
			"LARKSUITE_CLI_APP_ID":              cfg.AppID,
			"LARKSUITE_CLI_BRAND":               "feishu",
			"LARKSUITE_CLI_STRICT_MODE":         "bot",
			"LARKSUITE_CLI_TENANT_ACCESS_TOKEN": token,
		},
		Arguments: func(args []string) ([]string, error) { return feishuCLIArguments(args, "bot", "飞书应用账号") },
		ReadOnlyCommand: func(args []string) (string, bool) {
			if len(args) != 2 || args[0] != "auth" || args[1] != "status" {
				return "", false
			}
			return `{"ok":true,"identity":"bot","data":{"authorized":true,"credential_source":"cclow","message":"应用令牌可用，具体操作仍需对应的应用权限"}}`, true
		},
	}, nil
}

func (PersonalCLI) FailedWithoutEffect(args []string, exit int, stderr []byte) bool {
	if (exit != 2 && exit != 3) || len(args) < 2 || args[0] != "docs" || args[1] != "+create" {
		return false
	}
	var result struct {
		OK    *bool `json:"ok"`
		Error struct {
			Type          string   `json:"type"`
			Subtype       string   `json:"subtype"`
			Param         string   `json:"param"`
			Code          int      `json:"code"`
			MissingScopes []string `json:"missing_scopes"`
		} `json:"error"`
	}
	if json.Unmarshal(stderr, &result) != nil || result.OK == nil || *result.OK {
		return false
	}
	if exit == 2 {
		// The shortcut validates --content before executing any request.
		return result.Error.Type == "validation" && result.Error.Subtype == "invalid_argument" && result.Error.Param == "--content"
	}
	// Only the initial document creation requires this scope. Resource uploads
	// and other operations later in the shortcut may fail after a document exists.
	return result.Error.Type == "authorization" && result.Error.Subtype == "app_scope_not_applied" &&
		result.Error.Code == 99991672 && slices.Contains(result.Error.MissingScopes, "docx:document:create")
}

func (m *Manager) cliAuthBinding(ctx context.Context, p domain.Principal) (bindingConfig, string, error) {
	binding, ok := strings.CutPrefix(p.App, "feishu:")
	if !ok || binding == "" || p.User == "" {
		return bindingConfig{}, "", errors.New("请从飞书会话发起个人授权")
	}
	res, err := m.store.GetResource(ctx, p.Tenant, "feishu", binding, 0)
	if err != nil || !res.Enabled {
		return bindingConfig{}, "", errors.New("飞书机器人入口已停用")
	}
	cfg, err := decodeConfig(res)
	if err != nil {
		return bindingConfig{}, "", errors.New("飞书机器人配置不可用")
	}
	if p.UserIssuer != cfg.AppID {
		return bindingConfig{}, "", application.ErrCLIAuthRequired
	}
	secret, err := m.secret(ctx, p.Tenant, cfg.Secret)
	if err != nil {
		return bindingConfig{}, "", errors.New("飞书应用凭证不可用")
	}
	return cfg, secret, nil
}

// CLIAuthRequired replies to the original message in a private chat. A group
// request receives its consent link in a direct message to the sender.
func (m *Manager) CLIAuthRequired(ctx context.Context, accounts *application.PersonalCLIAccounts, run domain.Run, tool domain.ToolDefinition) string {
	if run.Origin == nil || run.User == "" || run.App != "feishu:"+run.Origin.BindingID {
		return ""
	}
	outbox, ok := m.store.(durableDeliveries)
	if !ok {
		return ""
	}
	private := strings.HasPrefix(run.Origin.ChatID, "p2p:")
	p := domain.Principal{Tenant: run.Tenant, App: run.App, User: run.User, ProjectUserID: run.ProjectUserID, UserIssuer: run.UserIssuer}
	started := accounts.Begin(ctx, p, tool, run.ID, func(send context.Context, notice application.CLIAuthNotice) error {
		cfg, secret, err := m.cliAuthBinding(send, p)
		if err != nil {
			return err
		}
		chat, payload, err := outbox.DeliverySource(send, run.Tenant, run.Origin.BindingID, run.Origin.MessageID)
		var meta inboxMetadata
		if err != nil || chat != run.Origin.ChatID || json.Unmarshal([]byte(payload), &meta) != nil || meta.AppID != cfg.AppID {
			return errors.New("飞书授权发起来源不可用")
		}
		replyTo := ""
		if private {
			replyTo = run.Origin.MessageID
		}
		err = m.sendCLIAuthNotice(send, cfg, secret, run.User, replyTo, run.ID, notice)
		if notice.URL != "" {
			m.update(scopeKey(run.Tenant, run.Origin.BindingID), func(s *connectionStatus) {
				s.AuthLinkState = "sent"
				if err != nil {
					s.AuthLinkState = "failed"
				}
			})
		}
		return err
	})
	if !started {
		return ""
	}
	if private {
		return "此调用需要个人授权。收到「打开授权页面」后完成授权，再发送原请求。"
	}
	return "此调用需要个人授权。收到飞书私信里的授权链接后完成授权，再发送原请求。"
}

func (m *Manager) sendCLIAuthNotice(ctx context.Context, cfg bindingConfig, secret, receiver, replyTo, runID string, notice application.CLIAuthNotice) error {
	token, err := m.tenantToken(ctx, cfg, secret)
	if err != nil {
		return errors.New("飞书授权消息暂不可用")
	}
	elements := []cardElement{markdown(notice.Text)}
	if notice.Code != "" {
		elements = append(elements, markdown("一次性码 "+notice.Code))
	}
	if notice.URL != "" {
		elements = append(elements, cardElement{
			"tag": "button", "type": "primary", "text": plainText("打开授权页面"),
			"behaviors": []map[string]string{{"type": "open_url", "default_url": notice.URL}},
		})
	}
	content := cardContent(elements...)
	id := sha256.Sum256([]byte(runID + "\x00" + content))
	payload := map[string]any{"msg_type": "interactive", "content": content, "uuid": hex.EncodeToString(id[:16])}
	path := "/open-apis/im/v1/messages?receive_id_type=open_id"
	if replyTo != "" {
		path = "/open-apis/im/v1/messages/" + url.PathEscape(replyTo) + "/reply"
		payload["reply_in_thread"] = false
	} else {
		payload["receive_id"] = receiver
	}
	body, _ := json.Marshal(payload)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(time.Duration(attempt) * 250 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return errors.New("飞书授权消息发送超时")
			case <-timer.C:
			}
		}
		res, err := m.request(ctx, http.MethodPost, path, token, body)
		if err != nil {
			continue
		}
		var result struct {
			Code *int `json:"code"`
		}
		err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result)
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
			continue
		}
		if res.StatusCode == http.StatusUnauthorized {
			m.discardToken(cfg, secret, token)
			token, err = m.tenantToken(ctx, cfg, secret)
			if err != nil {
				return errors.New("飞书授权消息凭证暂不可用")
			}
			continue
		}
		if res.StatusCode != http.StatusOK || err != nil || result.Code == nil || *result.Code != 0 {
			return errors.New("飞书拒绝发送授权消息")
		}
		return nil
	}
	return errors.New("飞书授权消息暂不可用")
}
