package httpapi_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type skillGroupResponse struct {
	ID         string                  `json:"id"`
	Name       string                  `json:"name"`
	Scope      string                  `json:"scope"`
	Version    int64                   `json:"version"`
	RevisionID string                  `json:"revision_id"`
	Skills     []core.PlatformSkillRef `json:"skills"`
}

func skillGroupFixture(t *testing.T) (*fixture, core.PlatformSkillRef, core.PlatformSkillRef) {
	t.Helper()
	root := t.TempDir()
	for _, id := range []string{"first", "second"} {
		dir := filepath.Join(root, id)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		markdown := "---\nname: example\ndescription: " + id + "\n---\nRead docs."
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(markdown), 0600); err != nil {
			t.Fatal(err)
		}
	}
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.DataRoot = root
		c.Tenants[0].Skills = []core.SkillSource{
			{Path: filepath.Join(root, "first"), Alias: "first"},
			{Path: filepath.Join(root, "second"), Alias: "second"},
		}
	})
	publish := func(id, source string) core.PlatformSkillRef {
		res, body := f.request(t, "POST", "/admin/v1/skills", "admin-key", "publish-"+id, map[string]string{
			"id": id, "source_project": "a", "source_skill": source,
		})
		expect(t, res, body, 201)
		return decode[core.PlatformSkillRef](t, body)
	}
	return f, publish("report", "first"), publish("search", "second")
}

func mutateSkillGroupFixture(t *testing.T, f *fixture, method, path, key, tag, patch string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, f.url+path, strings.NewReader(patch))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("If-Match", tag)
	if method == "PATCH" {
		req.Header.Set("Content-Type", "application/merge-patch+json")
	}
	res, err := f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, body
}

func TestPublicSkillGroupPinsPublishedRevisions(t *testing.T) {
	f, report, search := skillGroupFixture(t)
	const collection = "/admin/v1/skill-groups"
	const detail = collection + "/feishu"
	members := []core.PlatformSkillRef{report, search}
	input := map[string]any{"id": "feishu", "name": "飞书", "skills": members}
	res, body := f.request(t, "POST", collection, "admin-key", "create-group", input)
	expect(t, res, body, 201)
	if res.Header.Get("Location") != detail || res.Header.Get("ETag") != `"v1"` {
		t.Fatalf("unexpected create headers: %v", res.Header)
	}
	group := decode[skillGroupResponse](t, body)
	if group.ID != "feishu" || group.Name != "飞书" || group.Scope != "platform" || group.Version != 1 || group.RevisionID == "" || !reflect.DeepEqual(group.Skills, members) {
		t.Fatalf("unexpected group: %+v", group)
	}
	res, body = f.request(t, "GET", collection, "admin-key", "", nil)
	expect(t, res, body, 200)
	page := decode[struct {
		Items []skillGroupResponse `json:"items"`
	}](t, body)
	if !reflect.DeepEqual(page.Items, []skillGroupResponse{group}) {
		t.Fatalf("unexpected group list: %s", body)
	}
	res, body = mutateSkillGroupFixture(t, f, "PATCH", "/admin/v1/skills/report", "new-report", `"v1"`, `{"source_skill":"second"}`)
	expect(t, res, body, 200)
	if decode[core.PlatformSkillRef](t, body).RevisionID == report.RevisionID {
		t.Fatal("public report revision did not change")
	}
	res, body = f.request(t, "GET", detail, "admin-key", "", nil)
	expect(t, res, body, 200)
	if current := decode[skillGroupResponse](t, body); !reflect.DeepEqual(current, group) {
		t.Fatalf("new public Skill revision changed group membership: %+v", current)
	}
	res, body = f.request(t, "POST", "/admin/v1/tenants/b/skills", "admin-key", "attach-report", map[string]any{
		"id": "report", "platform_ref": group.Skills[0],
	})
	expect(t, res, body, 201)
	const patch = `{"name":"飞书办公"}`
	res, body = mutateSkillGroupFixture(t, f, "PATCH", detail, "rename-group", "", patch)
	expect(t, res, body, 428)
	res, body = mutateSkillGroupFixture(t, f, "PATCH", detail, "rename-group", `"v1"`, patch)
	expect(t, res, body, 200)
	renamed := decode[skillGroupResponse](t, body)
	if renamed.Name != "飞书办公" || renamed.Version != 2 || renamed.RevisionID == group.RevisionID || !reflect.DeepEqual(renamed.Skills, members) {
		t.Fatalf("unexpected renamed group: %+v", renamed)
	}
	res, body = mutateSkillGroupFixture(t, f, "PATCH", detail, "stale-group", `"v1"`, patch)
	expect(t, res, body, 412)
	res, body = mutateSkillGroupFixture(t, f, "DELETE", "/admin/v1/skills/search", "retire-search", `"v1"`, "")
	expect(t, res, body, 204)
	res, body = mutateSkillGroupFixture(t, f, "PATCH", detail, "rename-with-retired-member", `"v2"`, `{"name":"新名称"}`)
	expect(t, res, body, 409)
	res, body = f.request(t, "GET", detail, "admin-key", "", nil)
	expect(t, res, body, 200)
	if current := decode[skillGroupResponse](t, body); !reflect.DeepEqual(current, renamed) {
		t.Fatalf("retiring a member changed the saved group: %+v", current)
	}
	res, body = mutateSkillGroupFixture(t, f, "DELETE", detail, "retire-group", `"v2"`, "")
	expect(t, res, body, 204)
	res, body = mutateSkillGroupFixture(t, f, "PATCH", detail, "rename-group", `"v1"`, patch)
	expect(t, res, body, 200)
	if res.Header.Get("Idempotency-Replayed") != "true" || !reflect.DeepEqual(decode[skillGroupResponse](t, body), renamed) {
		t.Fatalf("unexpected replay after retirement: %s", body)
	}
	res, body = f.request(t, "GET", detail, "admin-key", "", nil)
	expect(t, res, body, 404)
	res, body = f.request(t, "GET", "/admin/v1/tenants/b/skills/report", "admin-key", "", nil)
	expect(t, res, body, 200)
	if !strings.Contains(string(body), `"description":"first"`) {
		t.Fatalf("retiring group changed attached Skill: %s", body)
	}
}

func TestPublicSkillGroupRequiresAdminAndValidMembers(t *testing.T) {
	f, report, search := skillGroupFixture(t)
	const path = "/admin/v1/skill-groups"
	res, body := f.request(t, "GET", path, "key-a", "", nil)
	expect(t, res, body, 403)
	res, body = f.request(t, "GET", "/admin/v1/tenants/a/skill-groups", "admin-key", "", nil)
	expect(t, res, body, 404)
	res, body = f.request(t, "GET", "/admin/v1/tenants/a/skills/first", "admin-key", "", nil)
	expect(t, res, body, 200)
	projectSkill := decode[core.PlatformSkillRef](t, body)
	res, body = mutateSkillGroupFixture(t, f, "DELETE", "/admin/v1/skills/search", "retire-search", `"v1"`, "")
	expect(t, res, body, 204)
	for _, tc := range []struct {
		name, id, title string
		skills          []core.PlatformSkillRef
		status          int
	}{
		{"missing-id", "", "飞书", []core.PlatformSkillRef{report}, 400},
		{"missing-name", "feishu", "   ", []core.PlatformSkillRef{report}, 400},
		{"empty", "feishu", "飞书", []core.PlatformSkillRef{}, 400},
		{"too-many", "feishu", "飞书", make([]core.PlatformSkillRef, 129), 400},
		{"duplicate", "feishu", "飞书", []core.PlatformSkillRef{report, report}, 400},
		{"cross-skill-revision", "feishu", "飞书", []core.PlatformSkillRef{{ID: report.ID, RevisionID: search.RevisionID}}, 400},
		{"project-skill", "feishu", "飞书", []core.PlatformSkillRef{projectSkill}, 400},
		{"retired", "feishu", "飞书", []core.PlatformSkillRef{search}, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := map[string]any{"name": tc.title, "skills": tc.skills}
			if tc.id != "" {
				input["id"] = tc.id
			}
			res, body := f.request(t, "POST", path, "admin-key", "invalid-"+tc.name, input)
			expect(t, res, body, tc.status)
		})
	}
	res, body = f.request(t, "GET", path+"/feishu", "admin-key", "", nil)
	expect(t, res, body, 404)
}
