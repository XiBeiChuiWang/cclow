package webconsole

import (
	"net/http"
	"net/http/httputil"
	"regexp"
)

var connectSessionPath = regexp.MustCompile(`^/connect/v1/sessions/[A-Za-z0-9_-]+$`)

// Connect pages are capability-authorized by Core. They never share the
// authenticated administrator reverse proxy or browser session lifecycle.
func (c *console) newConnectProxy() http.Handler {
	return &httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(c.core)
		p.Out.Host = c.core.Host
		p.Out.Header = make(http.Header)
		if accept := p.In.Header.Get("Accept"); accept != "" {
			p.Out.Header.Set("Accept", accept)
		}
	}, ModifyResponse: func(res *http.Response) error {
		res.Header.Del("Set-Cookie")
		res.Header.Del("Authorization")
		res.Header.Set("Cache-Control", "no-store")
		res.Header.Set("Referrer-Policy", "no-referrer")
		return nil
	}, ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
		problem(w, 502, "CORE_UNAVAILABLE", "Core service is unavailable")
	}}
}
func (c *console) serveConnect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != "GET" || (r.URL.Path != "/connect/v1/callback" && !connectSessionPath.MatchString(r.URL.Path)) {
		problem(w, 404, "NOT_FOUND", "resource not found")
		return
	}
	if len(r.URL.RawQuery) > 8192 {
		problem(w, 400, "INVALID_QUERY", "authorization query is too large")
		return
	}
	c.connectProxy.ServeHTTP(w, r)
}
