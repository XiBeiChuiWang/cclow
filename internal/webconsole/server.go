// Package webconsole hosts the independent administrator browser boundary.
// It has no database, runtime credential resolver or Agent engine dependency.
package webconsole

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Options struct {
	CoreURL     string
	AdminKeyEnv string
	Origin      string
	AssetRoot   string
	AllowHTTP   bool
	Now         func() time.Time
}
type console struct {
	options      Options
	key          string
	keyHash      [32]byte
	origin       *url.URL
	core         *url.URL
	cookieName   string
	now          func() time.Time
	mu           sync.Mutex
	sessions     map[[32]byte]*session
	failures     map[string]loginFailures
	proxy        http.Handler
	connectProxy http.Handler
}

func New(opts Options) (http.Handler, error) {
	core, e := url.Parse(opts.CoreURL)
	if e != nil || core.Host == "" || (core.Scheme != "http" && core.Scheme != "https") || core.User != nil || core.RawQuery != "" || core.Fragment != "" || (core.Path != "" && core.Path != "/") {
		return nil, fmt.Errorf("fixed Core URL must be an HTTP(S) origin")
	}
	origin, e := url.Parse(opts.Origin)
	if e != nil || origin.Host == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" || (origin.Scheme != "https" && !(origin.Scheme == "http" && opts.AllowHTTP)) {
		return nil, fmt.Errorf("Console Origin must be HTTPS; local HTTP requires explicit opt-in")
	}
	key := os.Getenv(opts.AdminKeyEnv)
	if key == "" {
		return nil, fmt.Errorf("administrator key environment reference is unset")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.AssetRoot != "" {
		opts.AssetRoot, e = filepath.Abs(opts.AssetRoot)
		if e != nil {
			return nil, e
		}
	}
	c := &console{options: opts, key: key, keyHash: sha256.Sum256([]byte(key)), origin: origin, core: core, cookieName: "__Host-cclow_session", now: opts.Now, sessions: map[[32]byte]*session{}, failures: map[string]loginFailures{}}
	if origin.Scheme == "http" {
		c.cookieName = "cclow_session"
	}
	c.connectProxy = c.newConnectProxy()
	c.proxy, e = c.newProxy()
	if e != nil {
		return nil, e
	}
	return c, nil
}
func problem(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"type": "urn:cclow:problem:" + strings.ToLower(code), "title": http.StatusText(status), "status": status, "code": code, "detail": message})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
func (c *console) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'")
	// Do not normalize an API path into a different, more privileged operation.
	if r.URL.Path != path.Clean(r.URL.Path) || strings.ContainsAny(r.URL.Path, "\\\x00") || strings.Contains(r.URL.EscapedPath(), "%") {
		problem(w, 404, "NOT_FOUND", "resource not found")
		return
	}
	if r.URL.Path == "/console/session" {
		c.sessionEndpoint(w, r)
		return
	}
	if r.URL.Path == "/connect" || strings.HasPrefix(r.URL.Path, "/connect/") {
		c.serveConnect(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/admin/v1/") || r.URL.Path == "/admin/v1" {
		c.serveProxy(w, r)
		return
	}
	for _, prefix := range []string{"/v1", "/ingress", "/console", "/metrics", "/openapi.json", "/healthz", "/readyz"} {
		if r.URL.Path == prefix || strings.HasPrefix(r.URL.Path, prefix+"/") {
			problem(w, 404, "NOT_FOUND", "resource not found")
			return
		}
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		problem(w, 405, "METHOD_NOT_ALLOWED", "method not allowed")
		return
	}
	if c.options.AssetRoot == "" {
		problem(w, 404, "CONSOLE_ASSETS_UNAVAILABLE", "build the management frontend first")
		return
	}
	filename := filepath.Join(c.options.AssetRoot, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/")))
	info, e := os.Stat(filename)
	if e == nil && !info.IsDir() {
		http.ServeFile(w, r, filename)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/assets/") || filepath.Ext(r.URL.Path) != "" {
		problem(w, 404, "NOT_FOUND", "asset not found")
		return
	}
	index := filepath.Join(c.options.AssetRoot, "index.html")
	if _, e = os.Stat(index); e != nil {
		problem(w, 404, "CONSOLE_ASSETS_UNAVAILABLE", "build the management frontend first")
		return
	}
	http.ServeFile(w, r, index)
}
