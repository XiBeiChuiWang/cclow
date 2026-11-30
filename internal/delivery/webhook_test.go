package delivery_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func webhookClaim(url string) core.DeliveryClaim {
	return core.DeliveryClaim{Delivery: core.Delivery{ID: "delivery", EventID: "evt", TargetKind: "webhook"}, Target: core.DeliveryTarget{Kind: "webhook", Webhook: &core.WebhookEndpoint{ID: "out", URL: url, SigningKeyID: "key1", SigningKeyEnv: "TEST_OUT_KEY"}}, Payload: []byte(`{"event_id":"evt","data":{"text":"answer"}}`)}
}
func TestSignedWebhookRetryPreservesPayload(t *testing.T) {
	t.Setenv("TEST_OUT_KEY", "outbound-secret")
	var bodies []string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		mac := hmac.New(sha256.New, []byte("outbound-secret"))
		mac.Write([]byte(r.Header.Get("X-Cclow-Timestamp") + "." + r.Header.Get("X-Cclow-Event-Id") + "."))
		mac.Write(raw)
		if r.Header.Get("X-Cclow-Signature") != "v1="+hex.EncodeToString(mac.Sum(nil)) || r.Header.Get("X-Cclow-Key-Id") != "key1" {
			t.Error("invalid outbound signature")
		}
		if len(bodies) == 1 {
			w.Header().Set("Retry-After", "999999999")
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	}))
	defer host.Close()
	s := delivery.NewSender(nil)
	claim := webhookClaim(host.URL)
	out, e := s.Send(context.Background(), claim)
	if e != nil || out.Status != "retry" || out.RetryAfter != 300*time.Second {
		t.Fatal(out, e)
	}
	out, e = s.Send(context.Background(), claim)
	if e != nil || out.Status != "delivered" || len(bodies) != 2 || bodies[0] != bodies[1] {
		t.Fatal(out, e, bodies)
	}
}
func TestWebhookRedirectAndAmbiguousAcceptance(t *testing.T) {
	t.Setenv("TEST_OUT_KEY", "secret")
	var forwarded bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forwarded = true }))
	defer target.Close()
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer host.Close()
	out, e := delivery.NewSender(nil).Send(context.Background(), webhookClaim(host.URL))
	if e != nil || out.Status != "failed" || forwarded {
		t.Fatal(out, e, forwarded)
	}
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		conn, _, _ := w.(http.Hijacker).Hijack()
		conn.Close()
	}))
	defer receiver.Close()
	out, e = delivery.NewSender(nil).Send(context.Background(), webhookClaim(receiver.URL))
	if e != nil || out.Status != "retry" || strings.Contains(out.Error.Message, "secret") {
		t.Fatal("ambiguous receiver acceptance was lost", out, e)
	}
}
