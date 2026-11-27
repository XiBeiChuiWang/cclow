package delivery

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type feishuToken struct {
	value string
	until time.Time
}

func tokenKey(tenant string, f *core.FeishuConfig, secret string) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + f.APIBase + "\x00" + f.AppID + "\x00" + secret))
	return hex.EncodeToString(sum[:])
}
func (s *Sender) postFeishu(ctx context.Context, path, token string, body any) (int, http.Header, []byte, error) {
	return s.requestFeishu(ctx, http.MethodPost, path, token, body)
}
func (s *Sender) requestFeishu(ctx context.Context, method, path, token string, body any) (int, http.Header, []byte, error) {
	var raw []byte
	var e error
	if body != nil {
		raw, e = json.Marshal(body)
		if e != nil {
			return 0, nil, nil, e
		}
	}
	req, e := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(raw))
	if e != nil {
		return 0, nil, nil, e
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, e := s.client.Do(req)
	if e != nil {
		return 0, nil, nil, e
	}
	defer res.Body.Close()
	raw, e = io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return res.StatusCode, res.Header, nil, deliveryError("FEISHU_RESPONSE_INVALID", "Feishu response is interrupted or too large", true)
	}
	return res.StatusCode, res.Header, raw, nil
}
func (s *Sender) getFeishuToken(ctx context.Context, tenant string, f *core.FeishuConfig) (string, string, core.DeliveryOutcome, error) {
	credential, secretErr := secret.Resolve(ctx, s.secrets, tenant, "channel", f.AppSecretEnv)
	appSecret := credential.Value
	if secretErr != nil {
		return "", "", core.DeliveryOutcome{Status: "blocked", Error: deliveryError("DELIVERY_CREDENTIAL_UNAVAILABLE", "Feishu application credential is unavailable", false)}, nil
	}
	cacheKey := tokenKey(tenant, f, appSecret)
	s.mu.Lock()
	cached := s.tokens[cacheKey]
	s.mu.Unlock()
	if cached.value != "" && cached.until.After(time.Now()) {
		return cached.value, cacheKey, core.DeliveryOutcome{}, nil
	}
	status, headers, raw, e := s.postFeishu(ctx, strings.TrimRight(f.APIBase, "/")+"/open-apis/auth/v3/tenant_access_token/internal", "", map[string]string{"app_id": f.AppID, "app_secret": appSecret})
	if e != nil {
		return "", cacheKey, core.DeliveryOutcome{Status: "retry", Error: deliveryError("FEISHU_TOKEN_UNAVAILABLE", "Feishu application token could not be obtained", true)}, nil
	}
	if status == 429 || status >= 500 {
		return "", cacheKey, core.DeliveryOutcome{Status: "retry", HTTPStatus: status, RetryAfter: RetryAfter(headers.Get("Retry-After"), time.Now()), Error: deliveryError("FEISHU_TOKEN_UNAVAILABLE", "Feishu application token service is unavailable", true)}, nil
	}
	var token struct {
		Code   *int   `json:"code"`
		Value  string `json:"tenant_access_token"`
		Expire int    `json:"expire"`
	}
	if status != 200 || json.Unmarshal(raw, &token) != nil || token.Code == nil || *token.Code != 0 || token.Value == "" || len(token.Value) > 8192 || token.Expire < 1 || token.Expire > 86400 {
		return "", cacheKey, core.DeliveryOutcome{Status: "blocked", HTTPStatus: status, Error: deliveryError("FEISHU_AUTH_FAILED", "Feishu rejected application authentication or returned an invalid token response", false)}, nil
	}
	s.mu.Lock()
	if len(s.tokens) >= 128 {
		oldest := ""
		for k, v := range s.tokens {
			if oldest == "" || v.until.Before(s.tokens[oldest].until) {
				oldest = k
			}
		}
		delete(s.tokens, oldest)
	}
	s.tokens[cacheKey] = feishuToken{token.Value, time.Now().Add(time.Duration(max(1, token.Expire-30)) * time.Second)}
	s.mu.Unlock()
	return token.Value, cacheKey, core.DeliveryOutcome{}, nil
}
func (s *Sender) feishu(ctx context.Context, claim core.DeliveryClaim) (core.DeliveryOutcome, error) {
	f := claim.Target.Feishu
	reply := claim.Target.Reply
	if f == nil || reply == nil || reply.ChatID == "" {
		return core.DeliveryOutcome{Status: "failed", Error: deliveryError("INVALID_DELIVERY_TARGET", "Feishu destination is invalid", false)}, nil
	}
	token, cacheKey, out, e := s.getFeishuToken(ctx, claim.TenantID, f)
	if e != nil || token == "" {
		return out, e
	}
	text, _ := json.Marshal(map[string]string{"text": claim.Text})
	sum := sha256.Sum256([]byte(claim.EventID + "\x00" + strconv.Itoa(claim.Part)))
	uuid := hex.EncodeToString(sum[:16])
	body := map[string]any{"msg_type": "text", "content": string(text), "uuid": uuid}
	path := strings.TrimRight(f.APIBase, "/") + "/open-apis/im/v1/messages"
	if reply.MessageID != "" {
		path += "/" + url.PathEscape(reply.MessageID) + "/reply"
		body["reply_in_thread"] = reply.ThreadID != ""
	} else {
		path += "?receive_id_type=chat_id"
		body["receive_id"] = reply.ChatID
	}
	status, headers, raw, e := s.postFeishu(ctx, path, token, body)
	if e != nil {
		return core.DeliveryOutcome{Status: "retry", Error: deliveryError("FEISHU_REPLY_UNCONFIRMED", "Feishu reply acceptance was not confirmed", true)}, nil
	}
	var response struct {
		Code *int `json:"code"`
		Data struct {
			MessageID string `json:"message_id"`
		} `json:"data"`
	}
	parseErr := json.Unmarshal(raw, &response)
	if status == 401 || parseErr == nil && response.Code != nil && (*response.Code == 99991663 || *response.Code == 99991668 || *response.Code == 99991661 || *response.Code == 99991664) {
		s.mu.Lock()
		delete(s.tokens, cacheKey)
		s.mu.Unlock()
		return core.DeliveryOutcome{Status: "retry", HTTPStatus: status, Error: deliveryError("FEISHU_TOKEN_EXPIRED", "Feishu token will refresh before the next delivery attempt", true)}, nil
	}
	if status == 408 || status == 429 || status >= 500 || parseErr == nil && response.Code != nil && (*response.Code == 99991400 || *response.Code == 99991401) {
		return core.DeliveryOutcome{Status: "retry", HTTPStatus: status, RetryAfter: RetryAfter(headers.Get("Retry-After"), time.Now()), Error: deliveryError("FEISHU_RETRYABLE_RESPONSE", "Feishu is rate limited or unavailable", true)}, nil
	}
	if status >= 200 && status < 300 && (parseErr != nil || response.Code == nil || *response.Code == 0 && response.Data.MessageID == "") {
		return core.DeliveryOutcome{Status: "retry", HTTPStatus: status, Error: deliveryError("FEISHU_REPLY_UNCONFIRMED", "Feishu reply response could not confirm message acceptance", true)}, nil
	}
	if status < 200 || status >= 300 || parseErr != nil || response.Code == nil || *response.Code != 0 || response.Data.MessageID == "" {
		return core.DeliveryOutcome{Status: "failed", HTTPStatus: status, Error: deliveryError("FEISHU_API_REJECTED", "Feishu rejected the reply or returned an invalid response", false)}, nil
	}
	return core.DeliveryOutcome{Status: "delivered", HTTPStatus: status, RemoteID: response.Data.MessageID}, nil
}

// CheckFeishu obtains a tenant token without sending any chat message.
func (s *Sender) CheckFeishu(ctx context.Context, tenant string, f *core.FeishuConfig) error {
	token, _, out, e := s.getFeishuToken(ctx, tenant, f)
	if e != nil {
		return e
	}
	if out.Error != nil {
		return out.Error
	}
	if token == "" {
		return deliveryError("FEISHU_AUTH_FAILED", "Feishu credential check failed", false)
	}
	return nil
}
