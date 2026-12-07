package localexec

import "os"

func cliProxyEnvironment() map[string]string {
	values := make(map[string]string)
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "no_proxy", "all_proxy"} {
		if value := os.Getenv(name); value != "" {
			values[name] = value
		}
	}
	return values
}
