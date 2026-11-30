package webconsole_test

import (
	"bufio"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/webconsole"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const origin = "http://console.test"
const testKey = "test-admin-private-value"

type fixture struct {
	server *httptest.Server
	cookie *http.Cookie
	csrf   string
	client *http.Client
}

func setup(t *testing.T, backend http.Handler, now func() time.Time) *fixture {
	t.Helper()
	core := httptest.NewServer(backend)
	t.Cleanup(core.Close)
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "index.html"), []byte("<!doctype html><html>console</html>"), 0600)
	t.Setenv("TEST_CONSOLE_KEY", testKey)
	h, e := webconsole.New(webconsole.Options{CoreURL: core.URL, AdminKeyEnv: "TEST_CONSOLE_KEY", Origin: origin, AssetRoot: root, AllowHTTP: true, Now: now})
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return &fixture{server: server, client: &http.Client{Timeout: 2 * time.Second}}
}
func (f *fixture) request(t *testing.T, method, path, body string, headers map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, f.server.URL+path, strings.NewReader(body))
	if f.cookie != nil {
		req.AddCookie(f.cookie)
	}
	if method != "GET" {
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", f.csrf)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	return res
}
func (f *fixture) login(t *testing.T) {
	res := f.request(t, "POST", "/console/session", `{"admin_key":"`+testKey+`"}`, nil)
	defer res.Body.Close()
	if res.StatusCode != 201 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("login: %d %s", res.StatusCode, b)
	}
	if len(res.Cookies()) != 1 {
		t.Fatal("missing cookie")
	}
	f.cookie = res.Cookies()[0]
	var meta struct {
		CSRF string `json:"csrf_token"`
	}
	json.NewDecoder(res.Body).Decode(&meta)
	f.csrf = meta.CSRF
	if f.csrf == "" {
		t.Fatal("missing CSRF")
	}
}
func TestAdministratorSessionAndProxyAreIndependentFromRuntime(t *testing.T) {
	seen := make(chan *http.Request, 1)
	f := setup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Clone(r.Context())
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"items":[],"has_more":false}`)
	}), nil)
	res := f.request(t, "GET", "/admin/v1/tenants", "", nil)
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal("unauthenticated management proxy")
	}
	f.login(t)
	if !f.cookie.HttpOnly || f.cookie.SameSite != http.SameSiteStrictMode || f.cookie.Path != "/" || f.cookie.Domain != "" {
		t.Fatal("unsafe session cookie")
	}
	res = f.request(t, "GET", "/admin/v1/tenants", "", map[string]string{"Authorization": "Bearer attacker", "X-User-ID": "forged", "X-Tenant-ID": "forged", "X-Forwarded-Host": "evil.example"})
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.Status)
	}
	upstream := <-seen
	if upstream.Header.Get("Authorization") != "Bearer "+testKey || upstream.Header.Get("Cookie") != "" || upstream.Header.Get("X-User-ID") != "" || upstream.Header.Get("X-Tenant-ID") != "" || upstream.Header.Get("X-Forwarded-Host") != "" {
		t.Fatal("browser identity headers reached fixed Core upstream")
	}
	for _, path := range []string{"/v1/info", "/ingress/v1/feishu/bot/events", "/admin/v1/arbitrary", "/admin/v1/tenants/../info"} {
		res = f.request(t, "GET", path, "", nil)
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Fatalf("proxy accepted unlisted path %s: %d", path, res.StatusCode)
		}
	}
}
func TestOriginCSRFAndLogout(t *testing.T) {
	f := setup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }), nil)
	res := f.request(t, "POST", "/console/session", `{"admin_key":"`+testKey+`"}`, map[string]string{"Origin": "https://evil.example"})
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("cross-origin login accepted")
	}
	f.login(t)
	res = f.request(t, "POST", "/admin/v1/tenants", `{"id":"project"}`, map[string]string{"X-CSRF-Token": "wrong"})
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("missing CSRF accepted")
	}
	res = f.request(t, "DELETE", "/console/session", "{}", nil)
	res.Body.Close()
	if res.StatusCode != 204 {
		t.Fatal(res.Status)
	}
	res = f.request(t, "GET", "/console/session", "", nil)
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal("logout retained session")
	}
}
func TestSessionIdleAndAbsoluteExpiration(t *testing.T) {
	var stamp atomic.Int64
	base := time.Now()
	stamp.Store(base.UnixNano())
	f := setup(t, http.NotFoundHandler(), func() time.Time { return time.Unix(0, stamp.Load()) })
	f.login(t)
	stamp.Store(base.Add(31 * time.Minute).UnixNano())
	res := f.request(t, "GET", "/console/session", "", nil)
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal("idle session remained active")
	}
	stamp.Store(base.UnixNano())
	f.login(t)
	for elapsed := 20 * time.Minute; elapsed < 8*time.Hour; elapsed += 20 * time.Minute {
		stamp.Store(base.Add(elapsed).UnixNano())
		res = f.request(t, "GET", "/console/session", "", nil)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal("active session prematurely expired", elapsed)
		}
	}
	stamp.Store(base.Add(8*time.Hour + time.Second).UnixNano())
	res = f.request(t, "GET", "/console/session", "", nil)
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal("absolute session lifetime extended")
	}
}
func TestProxyStreamsSSEAndClosesOnlySubscriptionOnLogout(t *testing.T) {
	disconnected := make(chan struct{})
	f := setup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: stream.ready\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(disconnected)
	}), nil)
	f.login(t)
	res := f.request(t, "GET", "/admin/v1/tenants/project/conversations/conversation/events/stream", "", nil)
	defer res.Body.Close()
	reader := bufio.NewReader(res.Body)
	line, e := reader.ReadString('\n')
	if e != nil || !strings.Contains(line, "stream.ready") {
		t.Fatal("SSE buffered", e, line)
	}
	logout := f.request(t, "DELETE", "/console/session", "{}", nil)
	logout.Body.Close()
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("logout did not close upstream subscription")
	}
}
func TestProxyPreservesRangeErrorsAndDoesNotServeSPAForAPI(t *testing.T) {
	f := setup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=2-5" || r.Header.Get("If-Range") != `"hash"` {
			t.Error("Range headers stripped")
		}
		w.Header().Set("Content-Range", "bytes 2-5/10")
		w.Header().Set("ETag", `"hash"`)
		w.WriteHeader(206)
		io.WriteString(w, "2345")
	}), nil)
	f.login(t)
	res := f.request(t, "GET", "/admin/v1/tenants/project/files/file/content", "", map[string]string{"Range": "bytes=2-5", "If-Range": `"hash"`})
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 206 || string(b) != "2345" || res.Header.Get("Content-Range") != "bytes 2-5/10" {
		t.Fatal("Range response lost")
	}
	for _, path := range []string{"/v1/info", "/console/missing", "/assets/missing.js"} {
		res = f.request(t, "GET", path, "", nil)
		b, _ = io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 404 || strings.Contains(string(b), "doctype") {
			t.Fatal("API error swallowed by SPA")
		}
	}
}
func TestHTTPSCookieAndExplicitDevelopmentHTTP(t *testing.T) {
	t.Setenv("TEST_CONSOLE_KEY", testKey)
	opts := webconsole.Options{CoreURL: "http://127.0.0.1:8080", Origin: origin, AdminKeyEnv: "TEST_CONSOLE_KEY"}
	if _, e := webconsole.New(opts); e == nil {
		t.Fatal("HTTP was enabled implicitly")
	}
	opts.Origin = "https://console.example"
	h, e := webconsole.New(opts)
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("POST", "https://console.example/console/session", strings.NewReader(`{"admin_key":"`+testKey+`"}`))
	req.Header.Set("Origin", opts.Origin)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || cookies[0].Name != "__Host-cclow_session" {
		t.Fatal("HTTPS cookie lacks host/secure boundary")
	}
}

func TestLoginDoesNotReturnKeyAndLimitsFailures(t *testing.T) {
	f := setup(t, http.NotFoundHandler(), nil)
	for i := 0; i < 6; i++ {
		res := f.request(t, "POST", "/console/session", `{"admin_key":"incorrect"}`, nil)
		res.Body.Close()
		want := 401
		if i == 5 {
			want = 429
		}
		if res.StatusCode != want {
			t.Fatalf("login limiter status %d want %d", res.StatusCode, want)
		}
	}
}

func TestActiveTransfersCloseOnSessionLogoutAndExpiry(t *testing.T) {
	for _, tc := range []struct{ kind, end string }{{"sse", "idle"}, {"sse", "absolute"}, {"range", "logout"}, {"range", "idle"}, {"range", "absolute"}} {
		t.Run(tc.kind+"/"+tc.end, func(t *testing.T) {
			var stamp atomic.Int64
			base := time.Now()
			stamp.Store(base.UnixNano())
			disconnected := make(chan struct{})
			f := setup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.kind == "sse" {
					w.Header().Set("Content-Type", "text/event-stream")
					io.WriteString(w, "event: stream.ready\ndata: {}\n\n")
				} else {
					if r.Header.Get("Range") != "bytes=0-7" {
						t.Error("Range was lost")
					}
					w.Header().Set("Content-Range", "bytes 0-7/100")
					w.Header().Set("Content-Length", "8")
					w.WriteHeader(206)
					io.WriteString(w, "ab")
				}
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				close(disconnected)
			}), func() time.Time { return time.Unix(0, stamp.Load()) })
			f.client.Timeout = 5 * time.Second
			f.login(t)
			path := "/admin/v1/tenants/project/conversations/conversation/events/stream"
			var headers map[string]string
			if tc.kind == "range" {
				path = "/admin/v1/tenants/project/files/file/content"
				headers = map[string]string{"Range": "bytes=0-7"}
			}
			res := f.request(t, "GET", path, "", headers)
			defer res.Body.Close()
			if tc.kind == "sse" {
				if line, e := bufio.NewReader(res.Body).ReadString('\n'); e != nil || !strings.Contains(line, "stream.ready") {
					t.Fatal("stream did not flush", line, e)
				}
			} else {
				prefix := make([]byte, 2)
				if _, e := io.ReadFull(res.Body, prefix); e != nil || string(prefix) != "ab" || res.StatusCode != 206 {
					t.Fatal("Range was not in flight", string(prefix), e)
				}
			}
			if tc.end == "logout" {
				logout := f.request(t, "DELETE", "/console/session", "{}", nil)
				logout.Body.Close()
				if logout.StatusCode != 204 {
					t.Fatal(logout.Status)
				}
			} else {
				elapsed := 31 * time.Minute
				if tc.end == "absolute" {
					elapsed = 8*time.Hour + time.Second
				}
				stamp.Store(base.Add(elapsed).UnixNano())
			}
			select {
			case <-disconnected:
			case <-time.After(3 * time.Second):
				t.Fatal("active upstream transfer survived session end")
			}
			remaining, _ := io.ReadAll(res.Body)
			if strings.Contains(string(remaining), testKey) {
				t.Fatal("credential entered stream")
			}
			after := f.request(t, "GET", "/console/session", "", nil)
			after.Body.Close()
			if after.StatusCode != 401 {
				t.Fatal("session survived", after.Status)
			}
		})
	}
}

func TestConnectProxyIsPublicAndNeverCarriesAdministratorIdentity(t *testing.T) {
	var calls atomic.Int32
	f := setup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		for _, name := range []string{"Authorization", "Cookie", "X-User-ID", "X-CSRF-Token", "X-Forwarded-Host"} {
			if r.Header.Get(name) != "" {
				t.Errorf("public connect leaked %s", name)
			}
		}
		if r.URL.Path != "/connect/v1/callback" || r.URL.Query().Get("state") != "fixture-state" {
			t.Errorf("connect path/query %s", r.URL)
		}
		w.Header().Set("Set-Cookie", "upstream=forbidden")
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<p>授权完成</p>")
	}), nil)
	res := f.request(t, "GET", "/connect/v1/callback?state=fixture-state&code=fixture-code", "", map[string]string{"Authorization": "Bearer attacker", "Cookie": "private=secret", "X-User-ID": "forged", "X-Forwarded-Host": "evil.test"})
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(b), "授权完成") || len(res.Cookies()) != 0 || calls.Load() != 1 {
		t.Fatalf("public callback: %d %s calls=%d", res.StatusCode, b, calls.Load())
	}
	for _, path := range []string{"/connect/v1/arbitrary", "/connect/v1/sessions/a/extra", "/connect/v1/sessions/a/../callback", "/connect/v1/callback/extra"} {
		res = f.request(t, "GET", path, "", nil)
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Fatalf("unlisted public route %s: %d", path, res.StatusCode)
		}
	}
	res = f.request(t, "POST", "/connect/v1/callback", "{}", nil)
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatal("public mutation proxy")
	}
	if calls.Load() != 1 {
		t.Fatal("unlisted request reached Core")
	}
}
