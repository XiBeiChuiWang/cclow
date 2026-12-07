package githubcli

import (
	"errors"
	"net/url"
	"strings"
)

type Personal struct {
	ClientID string
	oauth    *oauthOptions
}

func (g Personal) Arguments(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("请选择 GitHub CLI 的业务命令")
	}
	switch args[0] {
	case "api", "repo", "issue", "pr", "release", "run", "workflow", "search", "gist", "project", "label", "cache", "ruleset":
	default:
		return nil, errors.New("个人账号只支持 GitHub 业务命令")
	}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--" || arg == "--hostname" || strings.HasPrefix(arg, "--hostname="):
			return nil, errors.New("个人授权仅适用于 github.com")
		case arg == "-R" || arg == "--repo" || strings.HasPrefix(arg, "--repo=") || strings.HasPrefix(arg, "-R"):
			repo, consumed := flagValue(args[i:], "--repo", "-R")
			if !githubRepository(repo) {
				return nil, errors.New("个人授权仅适用于 github.com 上的仓库")
			}
			i += consumed
		case arg == "--header" || strings.HasPrefix(arg, "--header=") || strings.HasPrefix(arg, "-H"):
			header, consumed := flagValue(args[i:], "--header", "-H")
			name, _, found := strings.Cut(header, ":")
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "authorization", "proxy-authorization", "host":
				return nil, errors.New("个人授权的目标和认证头由服务设置")
			}
			if !found {
				return nil, errors.New("GitHub CLI 请求头格式无效")
			}
			i += consumed
		default:
			lower := strings.ToLower(arg)
			scheme, _, hasScheme := strings.Cut(lower, "://")
			explicitURL := hasScheme && (scheme == "https" || scheme == "http" || scheme == "ssh" || scheme == "git")
			if (explicitURL && !githubHTTPSURL(arg)) || strings.HasPrefix(lower, "git@") {
				return nil, errors.New("个人授权仅支持 GitHub 官方 HTTPS 地址")
			}
		}
	}
	return args, nil
}

func flagValue(args []string, name, short string) (string, int) {
	flag := args[0]
	if flag == name || flag == short {
		if len(args) > 1 {
			return args[1], 1
		}
		return "", 0
	}
	if value, ok := strings.CutPrefix(flag, name+"="); ok {
		return value, 0
	}
	return strings.TrimPrefix(strings.TrimPrefix(flag, short), "="), 0
}

func githubRepository(value string) bool {
	parts := strings.Split(value, "/")
	if len(parts) == 3 && strings.EqualFold(parts[0], "github.com") {
		parts = parts[1:]
	}
	return len(parts) == 2 && repositoryPart(parts[0]) && repositoryPart(parts[1])
}

func repositoryPart(value string) bool {
	return value != "" && value != "." && value != ".." && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("_.-", r))
	}) < 0
}

func githubHTTPSURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	hostname := u.Hostname()
	return strings.EqualFold(hostname, "github.com") || strings.EqualFold(hostname, "api.github.com")
}
