package main

import (
	"net/http"
	"net/url"
	"testing"
)

func TestHTTPSProxyAllowlist(t *testing.T) {
	proxy := &url.URL{Scheme: "http", Host: "proxy.example:8118"}
	base := &http.Transport{Proxy: http.ProxyURL(proxy)}
	transport, err := egressTransport(base, proxy.String(), " API.OPENAI.COM. , model.example ")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target  string
		proxied bool
	}{
		{"https://api.openai.com/v1/responses", true},
		{"https://API.OPENAI.COM.:443/v1/responses", true},
		{"https://model.example/", true},
		{"http://api.openai.com/", false},
		{"https://sub.api.openai.com/", false},
		{"https://api.openai.com.example/", false},
		{"https://service.example.net/", false},
		{"https://open.feishu.cn/", false},
	} {
		t.Run(tc.target, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, tc.target, nil)
			if err != nil {
				t.Fatal(err)
			}
			var want *url.URL
			if tc.proxied {
				want = proxy
			}
			got, err := transport.Proxy(req)
			if err != nil || (want == nil && got != nil) || (want != nil && (got == nil || got.String() != want.String())) {
				t.Fatalf("proxy = %v, err = %v, want %v", got, err, want)
			}
		})
	}

	unchanged, err := egressTransport(base, "", "")
	if err != nil || unchanged != base || base.Proxy == nil {
		t.Fatalf("omitting the allowlist should preserve the existing transport: %v", err)
	}
}

func TestHTTPSProxyRejectsInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct {
		proxy string
		hosts string
	}{
		{"", "api.openai.com"},
		{"http://proxy.example", ""},
		{"proxy.example:8118", "api.openai.com"},
		{"http://proxy.example/a", "api.openai.com"},
		{"http://proxy.example", "*.openai.com"},
		{"http://proxy.example", "https://api.openai.com"},
		{"http://proxy.example", "api.openai.com:443"},
	} {
		if _, err := egressTransport(&http.Transport{}, tc.proxy, tc.hosts); err == nil {
			t.Errorf("accepted proxy %q and hosts %q", tc.proxy, tc.hosts)
		}
	}
}
