package channel

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type FeishuResult struct {
	Challenge string
	Run       *core.Run
	Duplicate bool
}
type feishuPayload struct {
	Type      string `json:"type"`
	Token     string `json:"token"`
	Challenge string `json:"challenge"`
	Schema    string `json:"schema"`
	Header    *struct {
		EventID   string `json:"event_id"`
		EventType string `json:"event_type"`
		AppID     string `json:"app_id"`
		TenantKey string `json:"tenant_key"`
		Token     string `json:"token"`
	} `json:"header"`
	Event *struct {
		Sender struct {
			SenderType string `json:"sender_type"`
			SenderID   struct {
				OpenID string `json:"open_id"`
			} `json:"sender_id"`
		} `json:"sender"`
		Message struct {
			MessageID   string `json:"message_id"`
			ChatID      string `json:"chat_id"`
			ChatType    string `json:"chat_type"`
			ThreadID    string `json:"thread_id"`
			MessageType string `json:"message_type"`
			Content     string `json:"content"`
			Mentions    []struct {
				Key string `json:"key"`
				ID  struct {
					OpenID string `json:"open_id"`
				} `json:"id"`
			} `json:"mentions"`
		} `json:"message"`
	} `json:"event"`
}

func feishuSignature(headers http.Header, raw []byte, key string) bool {
	timestamp, nonce := headers.Get("X-Lark-Request-Timestamp"), headers.Get("X-Lark-Request-Nonce")
	seconds, e := strconv.ParseInt(timestamp, 10, 64)
	if e != nil || nonce == "" || len(nonce) > 256 || time.Since(time.Unix(seconds, 0)).Abs() > 300*time.Second {
		return false
	}
	actual, e := hex.DecodeString(headers.Get("X-Lark-Signature"))
	if e != nil || len(actual) != sha256.Size {
		return false
	}
	sum := sha256.New()
	sum.Write([]byte(timestamp))
	sum.Write([]byte(nonce))
	sum.Write([]byte(key))
	sum.Write(raw)
	return subtle.ConstantTimeCompare(actual, sum.Sum(nil)) == 1
}
func decryptFeishu(encrypted, key string) ([]byte, error) {
	buf, e := base64.StdEncoding.Strict().DecodeString(encrypted)
	if e != nil || len(buf) < 2*aes.BlockSize || (len(buf)-aes.BlockSize)%aes.BlockSize != 0 {
		return nil, authError()
	}
	digest := sha256.Sum256([]byte(key))
	block, e := aes.NewCipher(digest[:])
	if e != nil {
		return nil, authError()
	}
	plain := make([]byte, len(buf)-aes.BlockSize)
	cipher.NewCBCDecrypter(block, buf[:aes.BlockSize]).CryptBlocks(plain, buf[aes.BlockSize:])
	padding := int(plain[len(plain)-1])
	if padding < 1 || padding > aes.BlockSize || padding > len(plain) {
		return nil, authError()
	}
	for _, v := range plain[len(plain)-padding:] {
		if int(v) != padding {
			return nil, authError()
		}
	}
	return plain[:len(plain)-padding], nil
}
func opaqueID(v string) bool {
	if v == "" || len(v) > 256 {
		return false
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.' || r == ':') {
			return false
		}
	}
	return true
}
func (s *Service) Feishu(ctx context.Context, bindingID string, headers http.Header, raw []byte) (FeishuResult, error) {
	var result FeishuResult
	tenant, binding, e := s.cfg.LookupIngress(bindingID, "feishu")
	if e != nil {
		return result, e
	}
	f := binding.Feishu
	if f == nil || f.Mode == "websocket" || len(raw) > 1<<20 {
		return result, authError()
	}
	credential, secretErr := secret.Resolve(ctx, s.secrets, tenant.ID, "channel", f.VerificationTokenEnv)
	if secretErr != nil {
		return result, authError()
	}
	token := credential.Value
	if token == "" {
		return result, authError()
	}
	plain := raw
	signed := false
	var wrapper struct {
		Encrypt string `json:"encrypt"`
	}
	if json.Unmarshal(raw, &wrapper) != nil {
		return result, core.Invalid("INVALID_CHANNEL_INPUT", "invalid Feishu event JSON")
	}
	if f.EncryptKeyEnv != "" {
		credential, secretErr := secret.Resolve(ctx, s.secrets, tenant.ID, "channel", f.EncryptKeyEnv)
		if secretErr != nil {
			return result, authError()
		}
		encryptKey := credential.Value
		if encryptKey == "" || wrapper.Encrypt == "" {
			return result, authError()
		}
		if headers.Get("X-Lark-Signature") != "" {
			if !feishuSignature(headers, raw, encryptKey) {
				return result, authError()
			}
			signed = true
		}
		plain, e = decryptFeishu(wrapper.Encrypt, encryptKey)
		if e != nil {
			return result, e
		}
	} else if wrapper.Encrypt != "" {
		return result, authError()
	}
	var payload feishuPayload
	if json.Unmarshal(plain, &payload) != nil {
		return result, authError()
	}
	if payload.Type == "url_verification" {
		if subtle.ConstantTimeCompare([]byte(payload.Token), []byte(token)) != 1 || payload.Challenge == "" || len(payload.Challenge) > 4096 {
			return result, authError()
		}
		result.Challenge = payload.Challenge
		return result, nil
	}
	if f.EncryptKeyEnv != "" && !signed {
		return result, authError()
	}
	if payload.Schema != "2.0" || payload.Header == nil {
		return result, core.Invalid("INVALID_CHANNEL_INPUT", "Feishu v2 event header is required")
	}
	h := payload.Header
	if (f.EncryptKeyEnv == "" || h.Token != "") && subtle.ConstantTimeCompare([]byte(h.Token), []byte(token)) != 1 || h.AppID != f.AppID || f.TenantKey != "" && h.TenantKey != f.TenantKey {
		return result, authError()
	}
	return s.feishuMessage(ctx, tenant, binding, payload)
}

// feishuMessage is shared by authenticated webhook and SDK socket ingress.
func (s *Service) feishuMessage(ctx context.Context, tenant config.Tenant, binding config.Binding, payload feishuPayload) (FeishuResult, error) {
	var result FeishuResult
	f := binding.Feishu
	h := payload.Header
	if h.EventType != "im.message.receive_v1" {
		return result, nil
	}
	if !opaqueID(h.EventID) || payload.Event == nil {
		return result, core.Invalid("INVALID_CHANNEL_INPUT", "Feishu event identity and message are required")
	}
	event := payload.Event
	m := event.Message
	if event.Sender.SenderType != "user" || m.MessageType != "text" {
		return result, nil
	}
	if !opaqueID(m.MessageID) || !opaqueID(m.ChatID) || !opaqueID(event.Sender.SenderID.OpenID) || (m.ThreadID != "" && !opaqueID(m.ThreadID)) || (m.ChatType != "p2p" && m.ChatType != "group") {
		return result, core.Invalid("INVALID_CHANNEL_INPUT", "Feishu message context is invalid")
	}
	mentioned := false
	var content struct {
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(m.Content), &content) != nil {
		return result, core.Invalid("INVALID_CHANNEL_INPUT", "Feishu text content is invalid")
	}
	for _, mention := range m.Mentions {
		if mention.ID.OpenID == f.BotOpenID && f.BotOpenID != "" {
			mentioned = true
			content.Text = strings.ReplaceAll(content.Text, mention.Key, "")
		}
	}
	if m.ChatType == "group" && f.GroupPolicy != "all" && !mentioned {
		return result, nil
	}
	content.Text = strings.TrimSpace(content.Text)
	if content.Text == "" {
		return result, nil
	}
	thread := ""
	if m.ChatType == "group" {
		thread = m.ThreadID
	}
	metadata := map[string]json.RawMessage{}
	for k, v := range map[string]string{"channel": "feishu", "message_id": m.MessageID, "chat_id": m.ChatID, "thread_id": thread, "sender_open_id": event.Sender.SenderID.OpenID} {
		metadata[k], _ = json.Marshal(v)
	}
	// The semantic source is the message: protocol retries can have another event
	// envelope without creating a second user input for the same message.
	credentialContext := "group"
	if m.ChatType == "p2p" {
		credentialContext = "private"
	}
	envelope := Envelope{CredentialContext: credentialContext, ActorUserID: core.FeishuUserID(f.AppID, event.Sender.SenderID.OpenID), SourceRequestID: "feishu:" + m.MessageID, ConversationKey: "feishu:" + key(m.ChatType, m.ChatID, thread), Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: content.Text}}}, Metadata: metadata}
	run, dup, e := s.accept(ctx, tenant, binding, envelope, &core.FeishuReply{ChatID: m.ChatID, MessageID: m.MessageID, ThreadID: thread}, h.EventID)
	if e != nil {
		return result, e
	}
	result.Run = &run
	result.Duplicate = dup
	return result, nil
}
