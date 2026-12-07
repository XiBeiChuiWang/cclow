package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type githubSkillPreviewFixture struct {
	Files
	calls int
}

func (f *githubSkillPreviewFixture) ImportGitHubSkill(_ context.Context, repository, ref, directory string) (domain.SkillConfig, error) {
	f.calls++
	return domain.SkillConfig{
		Text: "# Preview",
		Source: &domain.GitHubSkillSource{
			Repository: repository, Ref: ref, Directory: directory,
			Commit: strings.Repeat("a", 40),
		},
	}, nil
}

func TestGitHubSkillPreviewRequiresAdminAndWorksForBothScopes(t *testing.T) {
	files := &githubSkillPreviewFixture{}
	engine := server.New()
	(&API{Files: files}).Register(engine, "tester", "fixture-password", false)
	request := func(path, payload string, extra ...ut.Header) *ut.ResponseRecorder {
		t.Helper()
		headers := append([]ut.Header{{Key: "Content-Type", Value: "application/json"}}, extra...)
		body := &ut.Body{Body: bytes.NewBufferString(payload), Len: len(payload)}
		return ut.PerformRequest(engine.Engine, http.MethodPost, path, body, headers...)
	}
	const route = "/admin/v1/skills/preview-github"
	const payload = `{"repository":"org/repo","ref":"tags/v1.0","directory":"skills/triage"}`
	if got := request(route, payload); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous preview returned %d", got.Code)
	}
	login := request("/admin/v1/session", `{"username":"tester","password":"fixture-password"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("fixture login failed: %d", login.Code)
	}
	cookie, err := http.ParseSetCookie(string(login.Result().Header.Peek("Set-Cookie")))
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	cookieHeader := ut.Header{Key: "Cookie", Value: cookie.Name + "=" + cookie.Value}
	if got := request(route, payload, cookieHeader); got.Code != http.StatusForbidden {
		t.Fatalf("preview without CSRF returned %d", got.Code)
	}
	token := ut.Header{Key: "X-CSRF-Token", Value: session.CSRF}
	for _, suffix := range []string{"", "?tenant_id=my-project"} {
		resp := request(route+suffix, payload, cookieHeader, token)
		var got domain.SkillConfig
		if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &got) != nil ||
			got.Source == nil || got.Source.Commit != strings.Repeat("a", 40) || got.Source.Directory != "skills/triage" {
			t.Fatalf("unexpected %q preview: %d %s", suffix, resp.Code, resp.Body.String())
		}
	}
	if files.calls != 2 {
		t.Fatalf("unexpected number of requests reaching importer: %d", files.calls)
	}
}
