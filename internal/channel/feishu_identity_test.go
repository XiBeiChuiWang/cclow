package channel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestFeishuBotDiscoveryRefreshesRemotelyExpiredCachedToken(t *testing.T) {
	tokens := 0
	expired := false
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			tokens++
			json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "token-" + strconv.Itoa(tokens), "expire": 7200})
			return
		}
		if r.URL.Path != "/open-apis/bot/v3/info" {
			t.Error("unexpected bot lookup path", r.URL.Path)
		}
		// Simulate a remote token expiring during laptop sleep while the SDK's
		// process-wide monotonic TTL still considers its cached token valid.
		if expired && r.Header.Get("Authorization") == "Bearer token-1" {
			w.Write([]byte(`{"code":99991663,"msg":"expired"}`))
			return
		}
		w.Write([]byte(`{"code":0,"bot":{"open_id":"bot"}}`))
	}))
	defer host.Close()
	f := &core.FeishuConfig{AppID: core.NewID("app"), APIBase: host.URL}
	if id, err := discoverFeishuBot(context.Background(), f, "secret"); err != nil || id != "bot" {
		t.Fatal(id, err)
	}
	expired = true
	if id, err := discoverFeishuBot(context.Background(), f, "secret"); err != nil || id != "bot" {
		t.Fatal("bot identity could not recover from an expired process-cached token", id, err)
	}
	if tokens < 2 {
		t.Fatal("bot discovery reused the process-wide token instead of obtaining a fresh credential")
	}
}
