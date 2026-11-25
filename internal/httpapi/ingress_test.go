package httpapi_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"
)

func ingressFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("TEST_INGRESS_A", "secret-a")
	t.Setenv("TEST_INGRESS_B", "secret-b")
	return setupConfigured(t, provider(answer), func(cfg *config.Config) {
		for i := range cfg.Tenants {
			id := cfg.Tenants[i].ID
			cfg.Tenants[i].Bindings = append(cfg.Tenants[i].Bindings, config.Binding{ID: "hook-" + id, Kind: "webhook", AgentID: "agent", Webhook: &core.WebhookIngress{Keys: map[string]string{"key1": "TEST_INGRESS_" + string(id[0]-'a'+'A')}}})
		}
	})
}
func postIngress(t *testing.T, f *fixture, binding, event, secret string, raw []byte, mutate func(*http.Request)) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest("POST", f.url+"/ingress/v1/webhooks/"+binding+"/events", bytes.NewReader(raw))
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("cclow-ingress-v1\n" + timestamp + "\n" + binding + "\n" + event + "\n"))
	mac.Write(raw)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Cclow-Event-Id", event)
	req.Header.Set("X-Cclow-Timestamp", timestamp)
	req.Header.Set("X-Cclow-Key-Id", "key1")
	req.Header.Set("X-Cclow-Signature", "v1="+hex.EncodeToString(mac.Sum(nil)))
	if mutate != nil {
		mutate(req)
	}
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}
func envelope(event, conversation, text string) []byte {
	raw, _ := json.Marshal(map[string]any{"source_request_id": event, "conversation_key": conversation, "input": core.Input{Content: []core.ContentBlock{{Type: "text", Text: text}}}})
	return raw
}
func TestWebhookIngressDurableReplayScopeAndConflict(t *testing.T) {
	f := ingressFixture(t)
	raw := envelope("event-one", "chat", "question")
	res, b := postIngress(t, f, "hook-a", "event-one", "secret-a", raw, nil)
	expect(t, res, b, 202)
	first := decode[core.Run](t, b)
	if first.TenantID != "a" || first.Trigger != "webhook" {
		t.Fatal(first)
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Go(func() {
			res, b := postIngress(t, f, "hook-a", "event-one", "secret-a", raw, nil)
			expect(t, res, b, 202)
			if decode[core.Run](t, b).ID != first.ID {
				t.Error("event replay created another Run")
			}
		})
	}
	wg.Wait()
	res, b = postIngress(t, f, "hook-a", "event-one", "secret-a", envelope("event-one", "chat", "changed"), nil)
	expect(t, res, b, 409)
	res, b = postIngress(t, f, "hook-b", "event-one", "secret-b", raw, nil)
	expect(t, res, b, 202)
	second := decode[core.Run](t, b)
	if second.TenantID != "b" || second.ConversationID == first.ConversationID {
		t.Fatal(second)
	}
	res, b = postIngress(t, f, "hook-a", "event-two", "secret-a", envelope("event-two", "other", "another context"), nil)
	expect(t, res, b, 202)
	if decode[core.Run](t, b).ConversationID == first.ConversationID {
		t.Fatal("context keys collapsed")
	}
}
func TestWebhookIngressAuthenticationAndFailedStorageAreNotAcknowledged(t *testing.T) {
	f := ingressFixture(t)
	raw := envelope("event", "chat", "question")
	for _, tc := range []struct {
		binding, event, secret string
		mutate                 func(*http.Request)
		status                 int
	}{
		{"hook-a", "event", "wrong", nil, 403},
		{"hook-b", "event", "secret-a", nil, 403},
		{"hook-a", "different", "secret-a", nil, 400},
		{"hook-a", "event", "secret-a", func(r *http.Request) { r.Header.Set("X-Cclow-Timestamp", "1") }, 403},
		{"hook-a", "event", "secret-a", func(r *http.Request) { r.Header.Set("X-Cclow-Key-Id", "unknown") }, 403},
		{"hook-a", "event", "secret-a", func(r *http.Request) {
			changed := append(append([]byte{}, raw...), '\n')
			r.Body = io.NopCloser(bytes.NewReader(changed))
			r.ContentLength = int64(len(changed))
		}, 403},
	} {
		res, b := postIngress(t, f, tc.binding, tc.event, tc.secret, raw, tc.mutate)
		expect(t, res, b, tc.status)
	}
	res, b := postIngress(t, f, "hook-a", "event", "secret-a", []byte(`{"source_request_id":"event","conversation_key":"chat","tenant_id":"b","input":{"content":[{"type":"text","text":"x"}]}}`), nil)
	expect(t, res, b, 400)
	res, b = f.request(t, "POST", "/v1/conversations", "key-a", "cannot-use-channel", `{"binding_id":"hook-a"}`)
	expect(t, res, b, 400)
	f.runtime.Close(t.Context())
	f.store.Close()
	res, b = postIngress(t, f, "hook-a", "event", "secret-a", raw, nil)
	if res.StatusCode < 500 {
		t.Fatal("database failure acknowledged", res.StatusCode, string(b))
	}
}

func TestWebhookSignatureBindsDestinationWithSharedSecrets(t *testing.T) {
	t.Setenv("SHARED_INGRESS_SECRET", "shared-secret")
	f := setupConfigured(t, provider(answer), func(cfg *config.Config) {
		for i := range cfg.Tenants {
			cfg.Tenants[i].Bindings = append(cfg.Tenants[i].Bindings, config.Binding{ID: "hook-" + cfg.Tenants[i].ID, Kind: "webhook", AgentID: "agent", Webhook: &core.WebhookIngress{Keys: map[string]string{"key1": "SHARED_INGRESS_SECRET"}}})
		}
	})
	raw := envelope("same-event", "chat", "question")
	res, b := postIngress(t, f, "hook-a", "same-event", "shared-secret", raw, nil)
	expect(t, res, b, 202)
	res, b = postIngress(t, f, "hook-a", "same-event", "shared-secret", raw, func(r *http.Request) { r.URL.Path = "/ingress/v1/webhooks/hook-b/events" })
	expect(t, res, b, 403)
}
