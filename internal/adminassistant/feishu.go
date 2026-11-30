package adminassistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type feishuSetup struct {
	ProjectID    string   `json:"project_id"`
	BindingID    string   `json:"binding_id"`
	ChannelID    string   `json:"channel_id"`
	Mode         string   `json:"mode"`
	ProviderID   string   `json:"provider_id,omitempty"`
	ConnectionID string   `json:"connection_id,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
}

func (a *Assistant) registerFeishuAction() {
	register(a, "prepare_feishu_cli", "配置飞书 CLI 授权", "为项目里的 lark-cli 绑定一条已接入的飞书机器人渠道和 OAuth 授权。user 模式由用户私聊机器人自行授权。project 模式可选已有账号连接或生成项目账号浏览器授权链接。scopes 填所需且应用已开通的飞书权限。", map[string]any{
		"project_id": schemaString, "binding_id": schemaString, "channel_id": schemaString, "mode": map[string]any{"type": "string", "enum": []string{"user", "project"}}, "provider_id": schemaString, "connection_id": schemaString, "scopes": schemaStrings,
	}, []string{"project_id", "binding_id", "channel_id", "mode"}, a.prepareFeishu)
}

func (a *Assistant) prepareFeishu(ctx context.Context, state *actionContext, in feishuSetup) (result, error) {
	if !config.ValidID(in.BindingID) || !config.ValidID(in.ChannelID) || (in.Mode != "project" && in.Mode != "user") || (in.Mode == "user" && in.ConnectionID != "") {
		return result{}, core.Invalid("INVALID_FEISHU_AUTH", "select a Feishu channel, CLI binding and valid project or user mode")
	}
	p, err := a.project(ctx, state, in.ProjectID)
	if err != nil {
		return result{}, err
	}
	r, binding, err := a.cliBinding(ctx, p, in.BindingID)
	if err != nil {
		return result{}, err
	}
	if binding.ID != "lark-cli" && !slices.Contains(binding.Provides, "lark-cli") {
		return result{}, core.Invalid("INVALID_FEISHU_AUTH", "the selected CLI binding must provide lark-cli")
	}
	provider, err := a.feishuProvider(ctx, p, state, in, binding.Auth)
	if err != nil {
		return result{}, err
	}
	auth := &core.CLIAuthBinding{ProviderID: provider.ID, Mode: in.Mode}
	var account core.CLIConnection
	if in.Mode == "project" {
		account, err = a.feishuProjectAccount(ctx, p, state, in, binding.Auth, provider.ID)
		if err != nil {
			return result{}, err
		}
		auth.ConnectionID = account.ID
	}
	if binding.Auth == nil || *binding.Auth != *auth {
		binding.Auth = auth
		if _, err := a.save(ctx, state, p, "cli-bindings", binding.ID, binding, r.Version); err != nil {
			return result{}, err
		}
	}
	data := map[string]any{"binding_id": binding.ID, "provider_id": provider.ID, "mode": in.Mode, "scopes": provider.Scopes}
	if in.Mode == "user" {
		data["next_step"] = "用户首次在私聊中触发 CLI 后打开授权链接"
		cfg, err := a.manager.Snapshot(ctx)
		if err != nil {
			return result{}, err
		}
		if cfg.PublicURL == "" {
			data["authorization_error"] = "部署未配置 public_url。请配置公网 HTTPS 地址，并在飞书应用登记 OAuth 回调。"
			return result{data: data, message: "已保存飞书个人授权绑定。部署缺少 OAuth 回调地址，用户暂时无法授权。", failed: true}, nil
		}
		return result{data: data, message: "已配置飞书个人授权，用户可在私聊中完成登录"}, nil
	}
	data["connection_id"], data["status"] = account.ID, account.Status
	if account.Status == "active" {
		return result{data: data, message: "已绑定项目的飞书授权账号"}, nil
	}
	session, err := a.manager.CreateCLIAuthSession(ctx, p, account.ID)
	if err != nil {
		data["authorization_error"] = safeError(err)
		return result{data: data, message: "已保存账号绑定。生成授权链接失败，" + core.AsError(err).Message, failed: true}, nil
	}
	data["next_step"] = "请在后台活动卡片打开浏览器授权链接，授权后可继续验证"
	return result{data: data, message: "已保存账号绑定，等待浏览器授权", url: session.ConnectURL}, nil
}

func (a *Assistant) feishuProvider(ctx context.Context, p core.Principal, state *actionContext, in feishuSetup, old *core.CLIAuthBinding) (core.CLIAuthProvider, error) {
	id := in.ProviderID
	if id == "" && old != nil {
		id = old.ProviderID
	}
	if id == "" {
		id = "feishu-" + in.ChannelID
		if !config.ValidID(id) {
			sum := sha256.Sum256([]byte(in.ChannelID))
			id = "feishu-" + hex.EncodeToString(sum[:16])
		}
	}
	if !config.ValidID(id) {
		return core.CLIAuthProvider{}, core.Invalid("INVALID_CLI_PROVIDER", "a valid provider_id is required")
	}
	scopes := slices.Clone(in.Scopes)
	slices.Sort(scopes)
	scopes = slices.Compact(scopes)
	provider, err := a.manager.Store.GetCLIAuthProvider(ctx, p.TenantID, id)
	if err == nil {
		previous := slices.Clone(provider.Scopes)
		slices.Sort(previous)
		if provider.Kind != "feishu_oauth" || provider.FeishuBindingID != in.ChannelID || len(scopes) > 0 && !slices.Equal(scopes, slices.Compact(previous)) {
			return provider, core.Conflict("CLI_PROVIDER_MISMATCH", "已有授权方式的飞书渠道或 scopes 不匹配，请选择匹配的方式或提供新的 provider_id")
		}
		return provider, nil
	}
	if core.AsError(err).HTTPStatus != 404 {
		return provider, err
	}
	if len(scopes) == 0 {
		scopes = []string{"offline_access"}
	}
	return a.manager.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: id, Label: "飞书 OAuth " + in.ChannelID, Kind: "feishu_oauth", FeishuBindingID: in.ChannelID, Scopes: scopes}, state.key+":provider")
}

func (a *Assistant) feishuProjectAccount(ctx context.Context, p core.Principal, state *actionContext, in feishuSetup, old *core.CLIAuthBinding, provider string) (core.CLIConnection, error) {
	connectionID := in.ConnectionID
	if connectionID == "" && old != nil && old.ProviderID == provider && old.Mode == "project" {
		connectionID = old.ConnectionID
	}
	if connectionID != "" {
		if !config.ValidID(connectionID) {
			return core.CLIConnection{}, core.Invalid("INVALID_CLI_CONNECTION", "a valid connection_id is required")
		}
		account, _, err := a.manager.Store.GetCLIConnection(ctx, p.TenantID, connectionID)
		if err == nil && (account.Mode != "project" || account.ProviderID != provider) {
			err = core.Invalid("INVALID_CLI_CONNECTION", "the account must belong to the selected provider in project mode")
		}
		return account, err
	}
	accounts, err := a.manager.ListCLIConnections(ctx, p)
	if err != nil {
		return core.CLIConnection{}, err
	}
	var matching []core.CLIConnection
	for _, account := range accounts {
		if account.Mode == "project" && account.ProviderID == provider && account.Status != "revoked" {
			matching = append(matching, account)
		}
	}
	if len(matching) > 1 {
		ids := make([]string, 0, len(matching))
		for _, account := range matching {
			ids = append(ids, account.ID)
		}
		return core.CLIConnection{}, core.Conflict("CLI_PROJECT_ACCOUNT_AMBIGUOUS", "请选择项目账号："+strings.Join(ids, ", "))
	}
	if len(matching) == 1 {
		return matching[0], nil
	}
	return a.manager.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: provider, Mode: "project", Label: "飞书项目账号"}, state.key+":account")
}
