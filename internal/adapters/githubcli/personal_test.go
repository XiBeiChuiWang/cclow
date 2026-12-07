package githubcli

import (
	"slices"
	"testing"
)

func TestPersonalArgumentsStayWithinConfiguredGitHubHost(t *testing.T) {
	g := Personal{}
	for _, args := range [][]string{
		{"api", "/user", "--jq", ".login"},
		{"api", "https://api.github.com/user"},
		{"api", "repos/example/project/issues", "-H", "Accept: application/vnd.github+json"},
		{"issue", "view", "7", "-R", "example/project"},
		{"pr", "view", "8", "--repo=github.com/example/project"},
		{"repo", "view", "https://github.com/example/project"},
	} {
		got, err := g.Arguments(args)
		if err != nil || !slices.Equal(got, args) {
			t.Errorf("approved command %v rejected: %v", args, err)
		}
	}
	for _, args := range [][]string{
		{"auth", "token"},
		{"api", "user", "--hostname", "enterprise.example"},
		{"api", "https://enterprise.example/user"},
		{"api", "http://api.github.com/user"},
		{"api", "https://api.github.com:8443/user"},
		{"api", "user", "-H", "Authorization: override"},
		{"api", "user", "--header=Host: enterprise.example"},
		{"issue", "view", "7", "-R", "enterprise.example/example/project"},
		{"pr", "view", "8", "--repo=enterprise.example/example/project"},
		{"issue", "view", "7", "-Renterprise.example/example/project"},
		{"repo", "clone", "ssh://git@enterprise.example/example/project"},
		{"repo", "clone", "git@enterprise.example:example/project"},
	} {
		if _, err := g.Arguments(args); err == nil {
			t.Errorf("command %v escaped managed GitHub credentials", args[:2])
		}
	}
}
