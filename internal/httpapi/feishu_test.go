package httpapi_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func feishuFixture(t *testing.T, apiBase string) *fixture {
	t.Helper()
	t.Setenv("FS_VERIFY", "verification-token")
	t.Setenv("FS_ENCRYPT", "encryption-key")
	t.Setenv("FS_SECRET", "application-secret")
	return setupConfigured(t, provider(answer), func(cfg *config.Config) {
		cfg.Tenants[0].Bindings = append(cfg.Tenants[0].Bindings, config.Binding{ID: "feishu-plain", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{AppID: "app", AppSecretEnv: "FS_SECRET", VerificationTokenEnv: "FS_VERIFY", TenantKey: "org", BotOpenID: "bot", GroupPolicy: "mentions", APIBase: apiBase}}, config.Binding{ID: "feishu-encrypted", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{AppID: "app", AppSecretEnv: "FS_SECRET", VerificationTokenEnv: "FS_VERIFY", EncryptKeyEnv: "FS_ENCRYPT", TenantKey: "org", BotOpenID: "bot", GroupPolicy: "mentions", APIBase: apiBase}})
	})
}
func encryptedEvent(raw []byte, badPadding bool) []byte {
	key := sha256.Sum256([]byte("encryption-key"))
	block, _ := aes.NewCipher(key[:])
	padding := aes.BlockSize - len(raw)%aes.BlockSize
	data := append(append([]byte{}, raw...), bytes.Repeat([]byte{byte(padding)}, padding)...)
	if badPadding {
		data[len(data)-1] = 0
	}
	iv := bytes.Repeat([]byte{42}, aes.BlockSize)
	ciphertext := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, data)
	out, _ := json.Marshal(map[string]string{"encrypt": base64.StdEncoding.EncodeToString(append(iv, ciphertext...))})
	return out
}
func feishuEvent(event, message, chat, chatType, thread, sender, mention string) []byte {
	mentions := []any{}
	if mention != "" {
		mentions = append(mentions, map[string]any{"key": "@_user_1", "id": map[string]string{"open_id": mention}})
	}
	openID := "user"
	if strings.HasPrefix(sender, "user:") {
		openID = strings.TrimPrefix(sender, "user:")
		sender = "user"
	}
	content, _ := json.Marshal(map[string]string{"text": "@_user_1 question"})
	raw, _ := json.Marshal(map[string]any{"schema": "2.0", "header": map[string]string{"event_id": event, "event_type": "im.message.receive_v1", "app_id": "app", "tenant_key": "org", "token": "verification-token"}, "event": map[string]any{"sender": map[string]any{"sender_type": sender, "sender_id": map[string]string{"open_id": openID}}, "message": map[string]any{"message_id": message, "chat_id": chat, "chat_type": chatType, "thread_id": thread, "root_id": "ordinary-reply-root", "message_type": "text", "content": string(content), "mentions": mentions}}})
	return raw
}
func postFeishu(t *testing.T, f *fixture, binding string, raw []byte, sign bool, mutate func(*http.Request)) (*http.Response, []byte) {
	t.Helper()
	return postIngressCustom(t, f, "/ingress/v1/feishu/"+binding+"/events", raw, func(r *http.Request) {
		if sign {
			timestamp := strconv.FormatInt(time.Now().Unix(), 10)
			nonce := "nonce"
			sum := sha256.Sum256(append([]byte(timestamp+nonce+"encryption-key"), raw...))
			r.Header.Set("X-Lark-Request-Timestamp", timestamp)
			r.Header.Set("X-Lark-Request-Nonce", nonce)
			r.Header.Set("X-Lark-Signature", hex.EncodeToString(sum[:]))
		}
		if mutate != nil {
			mutate(r)
		}
	})
}
func postIngressCustom(t *testing.T, f *fixture, path string, raw []byte, mutate func(*http.Request)) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest("POST", f.url+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	mutate(req)
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	var b bytes.Buffer
	b.ReadFrom(res.Body)
	return res, b.Bytes()
}
func TestFeishuChallengeAuthenticationAndContextMapping(t *testing.T) {
	f := feishuFixture(t, "http://unused.local")
	challenge := []byte(`{"type":"url_verification","token":"verification-token","challenge":"challenge-value"}`)
	for _, binding := range []string{"feishu-plain", "feishu-encrypted"} {
		raw := challenge
		if binding == "feishu-encrypted" {
			raw = encryptedEvent(challenge, false)
		}
		res, b := postFeishu(t, f, binding, raw, false, nil)
		expect(t, res, b, 200)
		if !strings.Contains(string(b), "challenge-value") {
			t.Fatal(string(b))
		}
	}
	bad := []byte(`{"type":"url_verification","token":"wrong","challenge":"x"}`)
	res, b := postFeishu(t, f, "feishu-plain", bad, false, nil)
	expect(t, res, b, 403)
	raw := feishuEvent("e1", "m1", "group", "group", "", "user", "bot")
	res, b = postFeishu(t, f, "feishu-encrypted", encryptedEvent(raw, false), true, nil)
	expect(t, res, b, 200)
	// Signed encrypted events authenticate with the Encrypt Key; a plaintext
	// verification token remains mandatory for plaintext events and challenges.
	withoutToken := bytes.ReplaceAll(raw, []byte(`,"token":"verification-token"`), nil)
	res, b = postFeishu(t, f, "feishu-encrypted", encryptedEvent(withoutToken, false), true, nil)
	expect(t, res, b, 200)
	// Same message delivered with another event ID still enters the Loop once.
	res, b = postFeishu(t, f, "feishu-encrypted", encryptedEvent(feishuEvent("e2", "m1", "group", "group", "", "user", "bot"), false), true, nil)
	expect(t, res, b, 200)
	for _, packet := range []struct{ event, message, chat, kind, thread, sender, mention string }{
		{"e3", "m2", "group", "group", "", "user:another-user", "bot"}, {"e4", "m3", "group", "group", "topic", "user", "bot"}, {"e5", "m4", "private", "p2p", "", "user", ""}, {"e6", "m5", "group", "group", "", "bot", "bot"}, {"e7", "m6", "group", "group", "", "user", "someone-else"},
	} {
		res, b = postFeishu(t, f, "feishu-encrypted", encryptedEvent(feishuEvent(packet.event, packet.message, packet.chat, packet.kind, packet.thread, packet.sender, packet.mention), false), true, nil)
		expect(t, res, b, 200)
	}
	page, e := f.store.ListRuns(context.Background(), "a", core.ListOptions{Limit: 100})
	if e != nil || len(page.Items) != 4 {
		t.Fatal("duplicate/ignored message created Run", page, e)
	}
	bySource := map[string]core.Run{}
	for _, r := range page.Items {
		bySource[r.SourceRequestID] = r
	}
	one := bySource["feishu:m1"]
	two := bySource["feishu:m2"]
	if one.InitiatedBy.UserID == nil || two.InitiatedBy.UserID == nil || *one.InitiatedBy.UserID == *two.InitiatedBy.UserID {
		t.Fatal("verified Feishu actor was not recorded per Run")
	}
	topic := bySource["feishu:m3"]
	private := bySource["feishu:m4"]
	if one.PersonalCredentialsAllowed() || two.PersonalCredentialsAllowed() || topic.PersonalCredentialsAllowed() || !private.PersonalCredentialsAllowed() {
		t.Fatal("verified group/private credential boundary lost")
	}
	if one.ConversationID == "" || one.ConversationID != two.ConversationID || one.ConversationID == topic.ConversationID || one.ConversationID == private.ConversationID {
		t.Fatal("group/topic/private context mismatch", page)
	}
	for _, tc := range []struct {
		raw    []byte
		sign   bool
		mutate func(*http.Request)
	}{
		{encryptedEvent(raw, false), false, nil}, {encryptedEvent(raw, true), true, nil}, {encryptedEvent(raw, false), true, func(r *http.Request) { r.Header.Set("X-Lark-Request-Timestamp", "1") }},
		{encryptedEvent(bytes.ReplaceAll(raw, []byte(`"app_id":"app"`), []byte(`"app_id":"other"`)), false), true, nil},
	} {
		res, b = postFeishu(t, f, "feishu-encrypted", tc.raw, tc.sign, tc.mutate)
		expect(t, res, b, 403)
	}
}
func TestFeishuReceiveRunOutboxAndReplyEndToEnd(t *testing.T) {
	replies := make(chan string, 1)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
			return
		}
		if strings.Contains(r.URL.Path, "/reactions") {
			w.Write([]byte(`{"code":0,"data":{"reaction_id":"typing-id"}}`))
			return
		}
		if r.URL.Path != "/open-apis/im/v1/messages/origin/reply" || r.Header.Get("Authorization") != "Bearer token" {
			t.Error("wrong origin/auth", r.URL.Path)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		replies <- body["content"].(string)
		w.Write([]byte(`{"code":0,"data":{"message_id":"reply-id"}}`))
	}))
	defer host.Close()
	f := feishuFixture(t, host.URL)
	worker := delivery.NewWorker(f.store, delivery.NewSender(nil), delivery.Options{PollInterval: 10 * time.Millisecond})
	worker.Start(context.Background())
	feedback := delivery.NewFeishuFeedbackWorker(f.store, delivery.NewSender(nil), delivery.Options{PollInterval: 10 * time.Millisecond})
	feedback.Start(context.Background())
	t.Cleanup(func() { feedback.Close(context.Background()); worker.Close(context.Background()) })
	res, b := postFeishu(t, f, "feishu-plain", feishuEvent("event", "origin", "chat", "p2p", "", "user", ""), false, nil)
	expect(t, res, b, 200)
	select {
	case content := <-replies:
		if !strings.Contains(content, "answer") {
			t.Fatal(content)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("accepted message never delivered final reply")
	}
	page, e := f.store.ListRuns(context.Background(), "a", core.ListOptions{})
	if e != nil || len(page.Items) != 1 || page.Items[0].Status != "succeeded" {
		t.Fatal(page, e)
	}
}

func TestFeishuProtocolEventIdentityCannotBeReused(t *testing.T) {
	f := feishuFixture(t, "http://unused.local")
	send := func(event, message string, status int) {
		res, b := postFeishu(t, f, "feishu-plain", feishuEvent(event, message, "chat", "p2p", "", "user", ""), false, nil)
		expect(t, res, b, status)
	}
	send("event-one", "message-one", 200)
	send("event-one", "message-two", 409)
	// A new protocol envelope for an existing message must also reserve its ID.
	send("event-two", "message-one", 200)
	send("event-two", "message-three", 409)
	page, err := f.store.ListRuns(t.Context(), "a", core.ListOptions{Limit: 100})
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
}

func TestFeishuAcknowledgementPrecedesSlowModelAndIsCleaned(t *testing.T) {
	ack, reply, cleared := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1)
	release := make(chan struct{})
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "tenant_access_token"):
			w.Write([]byte(`{"code":0,"tenant_access_token":"token","expire":7200}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reactions"):
			ack <- struct{}{}
			w.Write([]byte(`{"code":0,"data":{"reaction_id":"typing"}}`))
		case r.Method == http.MethodDelete:
			if !strings.HasSuffix(r.URL.Path, "/reactions/typing") {
				t.Error("wrong cleanup target", r.URL.Path)
			}
			cleared <- struct{}{}
			w.Write([]byte(`{"code":0,"data":{"reaction_id":"typing"}}`))
		default:
			reply <- struct{}{}
			w.Write([]byte(`{"code":0,"data":{"message_id":"final"}}`))
		}
	}))
	defer host.Close()
	t.Setenv("FS_VERIFY", "verification-token")
	t.Setenv("FS_SECRET", "secret")
	model := provider(func(ctx context.Context, _ core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		select {
		case <-release:
			return core.ModelResponse{Text: "answer", FinishReason: "stop"}, nil
		case <-ctx.Done():
			return core.ModelResponse{}, ctx.Err()
		}
	})
	f := setupConfigured(t, model, func(cfg *config.Config) {
		cfg.Tenants[0].Bindings = append(cfg.Tenants[0].Bindings, config.Binding{ID: "feishu-slow", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{AppID: "app", AppSecretEnv: "FS_SECRET", VerificationTokenEnv: "FS_VERIFY", BotOpenID: "bot", APIBase: host.URL}})
	})
	sender := delivery.NewSender(nil)
	worker := delivery.NewWorker(f.store, sender, delivery.Options{PollInterval: 10 * time.Millisecond})
	worker.Start(t.Context())
	defer worker.Close(context.Background())
	feedback := delivery.NewFeishuFeedbackWorker(f.store, sender, delivery.Options{PollInterval: 10 * time.Millisecond})
	feedback.Start(t.Context())
	defer feedback.Close(context.Background())
	res, b := postFeishu(t, f, "feishu-slow", feishuEvent("slow-event", "slow-origin", "chat", "p2p", "", "user", ""), false, nil)
	expect(t, res, b, 200)
	select {
	case <-ack:
	case <-time.After(3 * time.Second):
		t.Fatal("no acknowledgement while model is waiting")
	}
	select {
	case <-reply:
		t.Fatal("final answer sent before model finished")
	default:
	}
	close(release)
	select {
	case <-reply:
	case <-time.After(3 * time.Second):
		t.Fatal("final answer was not sent")
	}
	select {
	case <-cleared:
	case <-time.After(3 * time.Second):
		t.Fatal("processing reaction was not cleared")
	}
}
