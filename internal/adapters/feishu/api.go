package feishu

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type tokenState struct {
	value   string
	expires time.Time
}

func (m *Manager) secret(ctx context.Context, tenant, id string) (string, error) {
	if m.secrets == nil {
		return "", errors.New("飞书应用密钥不可用")
	}
	secret, err := m.secrets.Secret(ctx, tenant, id)
	if err != nil || secret == "" {
		return "", errors.New("飞书应用密钥不可用")
	}
	return secret, nil
}

func tokenKey(app, secret string) [32]byte { return sha256.Sum256([]byte(app + "\x00" + secret)) }

func (m *Manager) tenantToken(ctx context.Context, cfg bindingConfig, secret string) (string, error) {
	key := tokenKey(cfg.AppID, secret)
	m.tokenMu.Lock()
	current := m.tokens[key]
	m.tokenMu.Unlock()
	if current.value != "" && time.Now().Before(current.expires) {
		return current.value, nil
	}
	payload, _ := json.Marshal(map[string]string{"app_id": cfg.AppID, "app_secret": secret})
	response, err := m.request(ctx, http.MethodPost, "/open-apis/auth/v3/tenant_access_token/internal", "", payload)
	if err != nil {
		return "", errors.New("飞书应用令牌请求失败")
	}
	defer response.Body.Close()
	var body struct {
		Code   *int   `json:"code"`
		Token  string `json:"tenant_access_token"`
		Expire int    `json:"expire"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body) != nil || body.Code == nil || *body.Code != 0 || body.Token == "" || len(body.Token) > 8192 || body.Expire < 1 {
		return "", errors.New("飞书应用令牌不可用")
	}
	duration := time.Duration(min(body.Expire, 24*60*60)) * time.Second
	m.tokenMu.Lock()
	for id, token := range m.tokens {
		if time.Now().After(token.expires) {
			delete(m.tokens, id)
		}
	}
	m.tokens[key] = tokenState{value: body.Token, expires: time.Now().Add(duration - min(time.Minute, duration/10))}
	m.tokenMu.Unlock()
	return body.Token, nil
}

func (m *Manager) discardToken(cfg bindingConfig, secret, token string) {
	key := tokenKey(cfg.AppID, secret)
	m.tokenMu.Lock()
	if m.tokens[key].value == token {
		delete(m.tokens, key)
	}
	m.tokenMu.Unlock()
}

func (m *Manager) botIdentity(ctx context.Context, cfg bindingConfig, secret string) (string, error) {
	token, err := m.tenantToken(ctx, cfg, secret)
	if err != nil {
		return "", err
	}
	response, err := m.request(ctx, http.MethodGet, "/open-apis/bot/v3/info", token, nil)
	if err != nil {
		return "", errors.New("飞书机器人身份检查失败")
	}
	defer response.Body.Close()
	var body struct {
		Code *int `json:"code"`
		Bot  struct {
			OpenID string `json:"open_id"`
		} `json:"bot"`
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		m.discardToken(cfg, secret, token)
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body) != nil || body.Code == nil || *body.Code != 0 || !validOpaque(body.Bot.OpenID, 180) {
		return "", errors.New("飞书机器人身份检查失败")
	}
	return body.Bot.OpenID, nil
}

func (m *Manager) request(ctx context.Context, method, path, token string, body []byte) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, m.apiBase+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	return m.http.Do(request)
}

func (m *Manager) reply(ctx context.Context, cfg bindingConfig, secret string, d application.Delivery, thread bool, authorize func() error) (string, string) {
	route := messageRoute{path: "/open-apis/im/v1/messages/" + url.PathEscape(d.MessageID) + "/reply", thread: thread}
	return m.sendDelivery(ctx, cfg, secret, d, route, authorize)
}

func (m *Manager) sendScheduled(ctx context.Context, cfg bindingConfig, secret string, d application.Delivery, authorize func() error) (string, string) {
	params := url.Values{"receive_id_type": {d.Target.RecipientType}}
	route := messageRoute{path: "/open-apis/im/v1/messages?" + params.Encode(), receiver: d.Target.RecipientID}
	return m.sendDelivery(ctx, cfg, secret, d, route, authorize)
}

type messageRoute struct {
	path, receiver string
	thread         bool
}

func (m *Manager) sendDelivery(ctx context.Context, cfg bindingConfig, secret string, d application.Delivery, route messageRoute, authorize func() error) (string, string) {
	token, err := m.tenantToken(ctx, cfg, secret)
	if err != nil {
		return "retry", err.Error()
	}
	if route.receiver == "" && !validOpaque(d.MessageID, 256) {
		return "failed", "飞书原始消息标识无效"
	}
	text := strings.ToValidUTF8(d.Text, "�")
	if strings.TrimSpace(text) == "" {
		text = "任务已完成。"
	}
	images, files, missing, retry := m.prepareReplyArtifacts(ctx, cfg, secret, token, d)
	if retry != "" {
		return "retry", retry
	}
	if len(missing) > 0 {
		text += "\n\n飞书未能发送以下附件：" + strings.Join(missing, "、")
	}
	parts := append(cardReplies(text, images), files...)
	if authorize != nil {
		if err := authorize(); err != nil {
			if route.receiver != "" {
				return "retry", "无法登记飞书定时通知请求"
			}
			return "retry", "无法登记飞书最终回复请求"
		}
	}
	for index, part := range parts {
		state, detail := m.sendDeliveryPart(ctx, cfg, secret, token, d.ID, route, index, part)
		if state != "sent" {
			if index > 0 {
				// Feishu only deduplicates a UUID for a limited time. Keep a
				// partially delivered message from automatically replaying.
				if route.receiver != "" {
					return "unknown", "部分定时通知已送达。" + detail
				}
				return "unknown", "部分回复已送达。" + detail
			}
			return state, detail
		}
	}
	if len(missing) > 0 {
		return "sent", "卡片已送达，部分附件未能发送"
	}
	return "sent", ""
}

func (m *Manager) sendDeliveryPart(ctx context.Context, cfg bindingConfig, secret, token, id string, route messageRoute, index int, part replyPart) (string, string) {
	digest := sha256.Sum256([]byte(id + "\x00" + strconv.Itoa(index)))
	fields := map[string]any{"msg_type": part.kind, "content": part.content, "uuid": hex.EncodeToString(digest[:16])}
	proactive := route.receiver != ""
	operation := "回复"
	if proactive {
		fields["receive_id"] = route.receiver
		operation = "定时通知"
	} else {
		fields["reply_in_thread"] = route.thread
	}
	payload, _ := json.Marshal(fields)
	response, err := m.request(ctx, http.MethodPost, route.path, token, payload)
	if err != nil {
		return "unknown", "飞书" + operation + "结果未知"
	}
	var body struct {
		Code *int `json:"code"`
		Data struct {
			MessageID string `json:"message_id"`
		} `json:"data"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body)
	response.Body.Close()
	status := response.StatusCode
	if status == http.StatusTooManyRequests {
		return "retry", "飞书" + operation + "触发限流"
	}
	if status >= 500 || proactive && status == http.StatusRequestTimeout {
		return "unknown", fmt.Sprintf("飞书%s结果未知，HTTP %d", operation, status)
	}
	if status == http.StatusUnauthorized {
		m.discardToken(cfg, secret, token)
		return "retry", "飞书应用令牌失效"
	}
	if err == nil && body.Code != nil && (status == http.StatusOK || proactive && status >= 400) {
		switch *body.Code {
		case 230020, 99991400:
			return "retry", "飞书" + operation + "触发限流"
		case 99991663, 99991664, 99991668:
			m.discardToken(cfg, secret, token)
			return "retry", "飞书应用令牌失效"
		case 230049:
			if proactive {
				return "unknown", "飞书仍在发送定时通知"
			}
		}
	}
	if status >= 400 {
		return "failed", fmt.Sprintf("飞书拒绝%s，HTTP %d", operation, status)
	}
	if err != nil || status != http.StatusOK || body.Code == nil {
		return "unknown", "飞书返回的" + operation + "结果无法核实"
	}
	if *body.Code != 0 {
		return "failed", fmt.Sprintf("飞书拒绝%s，错误码 %d", operation, *body.Code)
	}
	if !validOpaque(body.Data.MessageID, 256) {
		return "unknown", "飞书" + operation + "缺少消息凭证"
	}
	return "sent", ""
}

func (m *Manager) download(ctx context.Context, cfg bindingConfig, secret string, in application.Inbox, attachment inboxAttachment, conversation string) (domain.File, error) {
	if !validOpaque(in.MessageID, 256) || !validOpaque(attachment.Key, 256) || (attachment.Kind != "file" && attachment.Kind != "image") {
		return domain.File{}, domain.ErrInvalid
	}
	token, err := m.tenantToken(ctx, cfg, secret)
	if err != nil {
		return domain.File{}, err
	}
	response, err := m.request(ctx, http.MethodGet, "/open-apis/im/v1/messages/"+url.PathEscape(in.MessageID)+"/resources/"+url.PathEscape(attachment.Key)+"?type="+attachment.Kind, token, nil)
	if err != nil {
		return domain.File{}, errors.New("飞书附件下载失败")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		m.discardToken(cfg, secret, token)
		return domain.File{}, errors.New("飞书应用令牌失效")
	}
	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
		return domain.File{}, errors.New("飞书附件暂不可用")
	}
	media, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if response.StatusCode != http.StatusOK || media == "application/json" || response.ContentLength > 32<<20 {
		return domain.File{}, domain.ErrInvalid
	}
	buffer := bufio.NewReader(response.Body)
	sample, _ := buffer.Peek(512)
	if media == "" || media == "application/octet-stream" {
		media = http.DetectContentType(sample)
	}
	name := attachment.Name
	if name == "" {
		_, params, _ := mime.ParseMediaType(response.Header.Get("Content-Disposition"))
		name = params["filename"]
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "\x00\r\n") {
		name = "feishu-" + in.MessageID
		extensions, _ := mime.ExtensionsByType(media)
		if len(extensions) > 0 {
			name += extensions[0]
		}
	}
	return m.files.PutFile(ctx, in.Tenant, conversation, name, media, "input", buffer)
}
