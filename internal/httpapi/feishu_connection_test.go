package httpapi_test

import (
	"bytes"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"net/http"
	"testing"
)

func TestFeishuConnectionStatusAdminOnlyAndSocketRejectsWebhookIngress(t *testing.T) {
	t.Setenv("SOCKET_SECRET", "fixture-secret")
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Tenants[0].Bindings = append(c.Tenants[0].Bindings, config.Binding{ID: "socket", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{Mode: "websocket", AppID: "socket-app", AppSecretEnv: "SOCKET_SECRET", GroupPolicy: "mentions", APIBase: "http://127.0.0.1:1"}})
	})
	path := "/admin/v1/tenants/a/channel-bindings/socket/connection"
	res, raw := f.request(t, "GET", path, "key-a", "", "")
	expect(t, res, raw, 403)
	res, raw = f.request(t, "GET", path, "admin-key", "", "")
	expect(t, res, raw, 200)
	if !bytes.Contains(raw, []byte(`"status":"disconnected"`)) || !bytes.Contains(raw, []byte(`"mode":"websocket"`)) || bytes.Contains(raw, []byte("fixture-secret")) {
		t.Fatal(string(raw))
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/b/channel-bindings/socket/connection", "admin-key", "", "")
	expect(t, res, raw, 404)
	res, raw = postIngressCustom(t, f, "/ingress/v1/feishu/socket/events", []byte(`{"type":"url_verification","token":"anything","challenge":"cannot-enable-webhook"}`), func(r *http.Request) {})
	expect(t, res, raw, 403)
}
