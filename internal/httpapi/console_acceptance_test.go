package httpapi_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/webconsole"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This exercises the actual Core, MySQL, Agent loop and independent Web proxy.
// The model is a deterministic fixture so acceptance never spends vendor quota.
func TestCoreWebAdministration(t *testing.T) {
	f := controlFixture(t)
	port := "0"
	if requested := os.Getenv("CCLOW_ACCEPTANCE_WEB_PORT"); requested != "" {
		port = requested
	}
	listener, e := net.Listen("tcp", "127.0.0.1:"+port)
	if e != nil {
		t.Fatal(e)
	}
	origin := "http://" + listener.Addr().String()
	assets, e := filepath.Abs("../../web/dist")
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("ACCEPTANCE_WEB_ADMIN", "admin-key")
	handler, e := webconsole.New(webconsole.Options{CoreURL: f.url, Origin: origin, AdminKeyEnv: "ACCEPTANCE_WEB_ADMIN", AssetRoot: assets, AllowHTTP: true})
	if e != nil {
		listener.Close()
		t.Fatal(e)
	}
	web := httptest.NewUnstartedServer(handler)
	web.Listener = listener
	web.Start()
	t.Cleanup(func() { web.CloseClientConnections(); web.Close() })
	client := &http.Client{Timeout: 5 * time.Second}
	var cookie *http.Cookie
	csrf := ""
	request := func(method, path string, body any) (*http.Response, []byte) {
		t.Helper()
		raw, _ := json.Marshal(body)
		if body == nil {
			raw = nil
		}
		req, _ := http.NewRequest(method, origin+path, bytes.NewReader(raw))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if method != "GET" {
			req.Header.Set("Origin", origin)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-CSRF-Token", csrf)
			req.Header.Set("Idempotency-Key", core.NewID("accept"))
		}
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		data, e := io.ReadAll(res.Body)
		if e != nil {
			t.Fatal(e)
		}
		return res, data
	}
	res, b := request("POST", "/console/session", map[string]string{"admin_key": "admin-key"})
	expect(t, res, b, 201)
	cookie = res.Cookies()[0]
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	json.Unmarshal(b, &session)
	csrf = session.CSRF
	res, b = request("GET", "/admin/v1/tenants", nil)
	expect(t, res, b, 200)
	if len(decode[core.Page[core.ControlResource]](t, b).Items) != 2 {
		t.Fatal("Web could not list all projects")
	}
	res, b = request("POST", "/admin/v1/secrets", map[string]any{"id": "shared", "purpose": "model", "value": "fixture-only"})
	expect(t, res, b, 201)
	res, b = request("POST", "/admin/v1/model-profiles", map[string]any{"id": "shared", "protocol": "openai_chat", "endpoint": "http://fixture.invalid", "model_id": "fixture", "credential_ref": core.SecretRef{Scope: "platform", ID: "shared"}})
	expect(t, res, b, 201)
	for _, tenant := range []string{"a", "b"} {
		res, b = request("POST", "/admin/v1/tenants/"+tenant+"/agents", map[string]any{"id": "shared-assistant", "model_ref": core.ModelRef{Scope: "platform", ID: "shared"}})
		expect(t, res, b, 201)
	}
	res, b = request("POST", "/admin/v1/tenants/a/debug/conversations", map[string]any{"agent_id": "shared-assistant", "title": "Web 验收"})
	expect(t, res, b, 201)
	conv := decode[core.Conversation](t, b)
	res, b = request("POST", "/admin/v1/tenants/a/debug/conversations/"+conv.ID+"/runs", map[string]any{"source_request_id": "web-acceptance", "input": core.Input{Content: []core.ContentBlock{{Type: "text", Text: "Hello through independent Web"}}}})
	expect(t, res, b, 202)
	run := decode[core.Run](t, b)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		res, b = request("GET", "/admin/v1/tenants/a/runs/"+run.ID, nil)
		expect(t, res, b, 200)
		run = decode[core.Run](t, b)
		if run.Terminal() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if run.Status != "succeeded" {
		t.Fatal("real debug Run failed", run.Status)
	}
	req, _ := http.NewRequest("GET", origin+"/admin/v1/tenants/a/conversations/"+conv.ID+"/events/stream", nil)
	req.AddCookie(cookie)
	res, e = client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	reader := bufio.NewReader(res.Body)
	first, e := reader.ReadString('\n')
	res.Body.Close()
	if e != nil || !strings.Contains(first, "stream.ready") {
		t.Fatal("Web did not flush real SSE", e, first)
	}
	res, b = request("GET", "/v1/info", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "GET", "/v1/conversations/"+conv.ID, "key-a", "", nil)
	expect(t, res, b, 404)
	if stopFile := os.Getenv("CCLOW_ACCEPTANCE_STOP_FILE"); stopFile != "" {
		t.Log("isolated acceptance Web:", origin)
		for until := time.Now().Add(20 * time.Minute); time.Now().Before(until); {
			if _, e = os.Stat(stopFile); e == nil {
				break
			}
			time.Sleep(time.Second)
		}
	}
}
