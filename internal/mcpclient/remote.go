package mcpclient

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"io"
	"net/http"
	"time"
)

type authTransport struct {
	secrets core.SecretResolver
	tenant  string
	base    http.RoundTripper
	ref     string
}

func (t authTransport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}
func (t authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header = req.Header.Clone()
	if t.ref != "" {
		credential, secretErr := secret.Resolve(req.Context(), t.secrets, t.tenant, "mcp", t.ref)
		if secretErr != nil {
			return nil, unavailable()
		}
		r.Header.Set("Authorization", "Bearer "+credential.Value)
	}
	res, e := t.base.RoundTrip(r)
	if e != nil {
		return nil, unavailable()
	}
	res.Body = &boundedBody{ReadCloser: res.Body, remaining: 2 << 20}
	return res, nil
}

type boundedBody struct {
	io.ReadCloser
	remaining int64
}

func (b *boundedBody) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		var v [1]byte
		n, e := b.ReadCloser.Read(v[:])
		if n > 0 {
			return 0, io.ErrUnexpectedEOF
		}
		return 0, e
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, e := b.ReadCloser.Read(p)
	b.remaining -= int64(n)
	return n, e
}
func (m *Manager) httpClient(tenant string, s core.MCPServer) *http.Client {
	base := http.RoundTripper(&http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 32, MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 10 * time.Second})
	var c http.Client
	if m.options.HTTPClient != nil {
		c = *m.options.HTTPClient
		if c.Transport != nil {
			base = c.Transport
		}
	}
	c.Timeout = 0
	c.Transport = authTransport{base: base, ref: s.BearerTokenEnv, secrets: m.options.Secrets, tenant: tenant}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}
