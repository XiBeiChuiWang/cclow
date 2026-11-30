package httpapi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/httpapi"
	"github.com/cloudwego/hertz/pkg/common/ut"
)

func TestCoreNeverServesManagementAssets(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"index.html": "<!doctype html><title>cclow console</title>", "assets/app.js": "console.log('console')", "favicon.svg": "<svg/>"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CCLOW_WEB_DIR", root)
	h := httpapi.New(nil, nil, runtimeIdentity{}, &config.Config{})
	defer h.Engine.Close()
	for _, tc := range []struct {
		path    string
		status  int
		content string
	}{{"/", 404, "NOT_FOUND"}, {"/assets/app.js", 404, "NOT_FOUND"}, {"/favicon.svg", 404, "NOT_FOUND"}, {"/assets/missing.js", 404, "NOT_FOUND"}, {"/v1/missing", 404, "NOT_FOUND"}} {
		r := ut.PerformRequest(h.Engine, "GET", tc.path, nil).Result()
		if r.StatusCode() != tc.status || !strings.Contains(string(r.Body()), tc.content) {
			t.Errorf("%s: %d %s", tc.path, r.StatusCode(), r.Body())
		}
		if tc.path == "/v1/missing" && !strings.Contains(string(r.Header.ContentType()), "application/problem+json") {
			t.Error("API 404 became an HTML page")
		}
	}
	outside := filepath.Join(t.TempDir(), "private.js")
	if err := os.WriteFile(outside, []byte("private-content"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "assets", "outside.js")); err != nil {
		t.Fatal(err)
	}
	r := ut.PerformRequest(h.Engine, "GET", "/assets/outside.js", nil).Result()
	if r.StatusCode() != 404 || strings.Contains(string(r.Body()), "private-content") {
		t.Fatal("escaped frontend directory", r.StatusCode())
	}
}

func TestWebConsoleSameOriginAndForeignOrigins(t *testing.T) {
	h := httpapi.New(nil, nil, runtimeIdentity{}, &config.Config{})
	defer h.Engine.Close()
	for _, tc := range []struct {
		origin string
		status int
	}{{"http://localhost:8080", 200}, {"https://evil.example", 403}, {"http://localhost:8080.evil.example", 403}, {"http://localhost:8080@evil.example", 403}, {"null", 403}} {
		r := ut.PerformRequest(h.Engine, "GET", "http://localhost:8080/healthz", nil, ut.Header{Key: "Origin", Value: tc.origin}).Result()
		if r.StatusCode() != tc.status {
			t.Errorf("origin %q: %d, want %d", tc.origin, r.StatusCode(), tc.status)
		}
	}
	r := ut.PerformRequest(h.Engine, "POST", "http://localhost:8080/v1/conversations", nil, ut.Header{Key: "Origin", Value: "http://localhost:8080"}).Result()
	if r.StatusCode() != 401 {
		t.Error("same-origin POST must reach Bearer authentication", r.StatusCode())
	}
}

func TestWebConsoleTunnelPreflightKeepsOriginRestrictions(t *testing.T) {
	h := httpapi.New(nil, nil, runtimeIdentity{}, &config.Config{CORSOrigins: []string{"https://console.example"}})
	defer h.Engine.Close()
	for _, tc := range []struct {
		origin string
		status int
	}{{"https://console.example", 204}, {"https://evil.example", 403}} {
		r := ut.PerformRequest(h.Engine, "OPTIONS", "/v1/config/model-profiles", nil,
			ut.Header{Key: "Origin", Value: tc.origin},
			ut.Header{Key: "Access-Control-Request-Method", Value: "GET"},
			ut.Header{Key: "Access-Control-Request-Headers", Value: "authorization,ngrok-skip-browser-warning"},
		).Result()
		if r.StatusCode() != tc.status {
			t.Errorf("origin %q: %d, want %d", tc.origin, r.StatusCode(), tc.status)
		}
		if tc.status == 204 && !strings.Contains(string(r.Header.Peek("Access-Control-Allow-Headers")), "ngrok-skip-browser-warning") {
			t.Error("tunnel request header missing from preflight response")
		}
	}
}
