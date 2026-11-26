package webconsole

import (
	"encoding/json"
	apicontract "github.com/XiBeiChuiWang/cclow/docs/api"
	"net/http"
	"net/http/httputil"
	"regexp"
	"strings"
)

type proxyRoute struct {
	method string
	path   *regexp.Regexp
}

var forwardedHeaders = []string{"Accept", "Content-Type", "Idempotency-Key", "If-Match", "If-None-Match", "Range", "If-Range", "Last-Event-ID", "X-Request-ID"}

func (c *console) newProxy() (http.Handler, error) {
	proxy := &httputil.ReverseProxy{FlushInterval: -1, Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(c.core)
		r.Out.Host = c.core.Host
		headers := make(http.Header)
		for _, name := range forwardedHeaders {
			for _, value := range r.In.Header.Values(name) {
				headers.Add(name, value)
			}
		}
		headers.Set("Authorization", "Bearer "+c.key)
		r.Out.Header = headers
	}, ModifyResponse: func(res *http.Response) error {
		res.Header.Del("Set-Cookie")
		res.Header.Del("Authorization")
		return nil
	}, ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
		problem(w, 502, "CORE_UNAVAILABLE", "Core service is unavailable")
	}}
	return proxy, nil
}
func managementRoutes() ([]proxyRoute, error) {
	var contract struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if e := json.Unmarshal(apicontract.AdminOpenAPI, &contract); e != nil {
		return nil, e
	}
	routes := []proxyRoute{}
	for path, methods := range contract.Paths {
		if !strings.HasPrefix(path, "/admin/v1/") {
			continue
		}
		pattern := regexp.QuoteMeta(path)
		pattern = regexp.MustCompile(`\\\{[^}]+\\\}`).ReplaceAllString(pattern, `[^/]+`)
		rx, e := regexp.Compile("^" + pattern + "$")
		if e != nil {
			return nil, e
		}
		for method := range methods {
			routes = append(routes, proxyRoute{strings.ToUpper(method), rx})
		}
	}
	return routes, nil
}

var allowedRoutes, routeError = managementRoutes()

func (c *console) serveProxy(w http.ResponseWriter, r *http.Request) {
	if routeError != nil {
		problem(w, 503, "CONTRACT_UNAVAILABLE", "management contract unavailable")
		return
	}
	allowed := false
	for _, route := range allowedRoutes {
		if route.method == r.Method && route.path.MatchString(r.URL.Path) {
			allowed = true
			break
		}
	}
	if !allowed {
		problem(w, 404, "NOT_FOUND", "management operation is not published")
		return
	}
	s, ok := c.readSession(r, true)
	if !ok {
		problem(w, 401, "SESSION_REQUIRED", "administrator login required")
		return
	}
	if r.Method != "GET" && !c.writeAuthorized(r, s) {
		problem(w, 403, "CSRF_REJECTED", "same-origin request and CSRF token required")
		return
	}
	const maxBody = (20 << 20) + (64 << 10)
	if r.ContentLength > maxBody {
		problem(w, 413, "REQUEST_TOO_LARGE", "request exceeds 20 MiB plus form overhead")
		return
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	}
	if r.Header.Get("Upgrade") != "" {
		problem(w, 400, "INVALID_UPGRADE", "HTTP and SSE only")
		return
	}
	ctx, cancel := c.subscriptionContext(r, s)
	defer cancel()
	c.proxy.ServeHTTP(w, r.WithContext(ctx))
}
