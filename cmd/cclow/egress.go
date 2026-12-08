package main

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var proxyDNSLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func egressTransport(base *http.Transport, proxyURL, hostList string) (*http.Transport, error) {
	proxyURL, hostList = strings.TrimSpace(proxyURL), strings.TrimSpace(hostList)
	if proxyURL == "" && hostList == "" {
		return base, nil
	}
	if hostList == "" {
		return nil, fmt.Errorf("AGENT_HTTPS_PROXY_HOSTS is required when AGENT_HTTPS_PROXY_URL is set")
	}
	proxy, err := url.Parse(proxyURL)
	if err != nil || (proxy.Scheme != "http" && proxy.Scheme != "https") ||
		proxy.Hostname() == "" || (proxy.Path != "" && proxy.Path != "/") ||
		proxy.ForceQuery || proxy.RawQuery != "" || proxy.Fragment != "" {
		return nil, fmt.Errorf("AGENT_HTTPS_PROXY_URL must be an HTTP or HTTPS proxy URL when AGENT_HTTPS_PROXY_HOSTS is set")
	}

	hosts := make(map[string]struct{})
	for _, entry := range strings.Split(hostList, ",") {
		host := proxyHostname(strings.TrimSpace(entry))
		for _, label := range strings.Split(host, ".") {
			if !proxyDNSLabel.MatchString(label) {
				return nil, fmt.Errorf("AGENT_HTTPS_PROXY_HOSTS must contain comma-separated exact hostnames")
			}
		}
		hosts[host] = struct{}{}
	}

	transport := base.Clone()
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		if _, listed := hosts[proxyHostname(req.URL.Hostname())]; req.URL.Scheme == "https" && listed {
			return proxy, nil
		}
		return nil, nil
	}
	return transport, nil
}

func proxyHostname(host string) string {
	return strings.ToLower(strings.TrimSuffix(host, "."))
}
