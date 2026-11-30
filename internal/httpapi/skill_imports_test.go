package httpapi_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func skillMultipartRequest(t *testing.T, f *fixture, key, filename string, data []byte, duplicate bool) (*http.Response, []byte) {
	t.Helper()
	return skillMultipartRequestAt(t, f, "/admin/v1/tenants/a/skill-imports", key, filename, data, duplicate)
}

func skillMultipartRequestAt(t *testing.T, f *fixture, path, key, filename string, data []byte, duplicate bool) (*http.Response, []byte) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, e := w.CreateFormFile("file", filename)
	if e != nil {
		t.Fatal(e)
	}
	part.Write(data)
	if duplicate {
		part, _ = w.CreateFormFile("file", filename)
		part.Write(data)
	}
	w.Close()
	req, _ := http.NewRequest("POST", f.url+path, &b)
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(res.Body)
	if e != nil {
		t.Fatal(e)
	}
	return res, raw
}

func TestPublicSkillImportPublishesWithoutProjectAndKeepsPinnedRevision(t *testing.T) {
	root := t.TempDir()
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.DataRoot = root
		c.Tenants, c.AccessKeys = nil, nil
	})
	const imports, jobs = "/admin/v1/skill-imports", "/admin/v1/management-jobs/"
	m, e := control.New(t.Context(), f.store, f.cfg)
	if e != nil {
		t.Fatal(e)
	}
	worker := control.NewManagementWorker(m)
	worker.Handle("skill_import", m.RunSkillImport)
	run := func() {
		t.Helper()
		if worked, e := worker.Once(t.Context()); e != nil || !worked {
			t.Fatal(worked, e)
		}
	}
	upload := func(key, filename string, data []byte) core.ManagementJob {
		t.Helper()
		res, raw := skillMultipartRequestAt(t, f, imports, key, filename, data, false)
		expect(t, res, raw, 202)
		job := decode[core.ManagementJob](t, raw)
		if job.TenantID != "" || job.ID == "" || res.Header.Get("Location") != jobs+job.ID {
			t.Fatalf("unexpected job scope or location: %s %v", raw, res.Header)
		}
		return job
	}
	assertRequest := func(method, path, key string, body any, status int) (*http.Response, []byte) {
		t.Helper()
		res, raw := f.request(t, method, path, "admin-key", key, body)
		expect(t, res, raw, status)
		return res, raw
	}

	markdown := []byte("---\nname: guide\ndescription: First public version\n---\nRead the guide.")
	first := upload("upload-first-public", "SKILL.md", markdown)
	retry := upload("upload-first-public", "SKILL.md", markdown)
	if first.ID != retry.ID {
		t.Fatalf("upload replay got %s, want %s", retry.ID, first.ID)
	}
	firstApply := imports + "/" + first.ID + "/skills"
	const apply = `{"id":"team-guide","path":"."}`
	assertRequest("POST", firstApply, "too-early", apply, 409)
	run()
	_, raw := assertRequest("GET", jobs+first.ID, "", nil, 200)
	job := decode[core.ManagementJob](t, raw)
	if job.Status != "succeeded" || !bytes.Contains(raw, []byte(`"path":"."`)) {
		t.Fatalf("unexpected preview: %s", raw)
	}
	res, raw := assertRequest("POST", firstApply, "publish-first-public", apply, 201)
	public := decode[core.ControlResource](t, raw)
	if public.Version != 1 || public.Scope != core.ScopePlatform || public.RevisionID == "" ||
		res.Header.Get("Location") != "/admin/v1/skills/team-guide" || res.Header.Get("ETag") != `"v1"` ||
		bytes.Contains(raw, []byte("source_project")) || bytes.Contains(raw, []byte(root)) ||
		!bytes.Contains(raw, []byte(`"provenance"`)) {
		t.Fatalf("unexpected published resource: %s %v", raw, res.Header)
	}
	assertRequest("POST", firstApply, "id-exists", apply, 409)

	assertRequest("POST", "/admin/v1/tenants", "create-project", `{"id":"a"}`, 201)
	const project = "/admin/v1/tenants/a"
	assertRequest("GET", project+"/management-jobs/"+first.ID, "", nil, 404)
	assertRequest("POST", project+"/skill-imports/"+first.ID+"/skills", "project-cannot-apply", apply, 404)
	_, raw = assertRequest("POST", project+"/skill-imports", "project-github", `{"repository":"acme/skills"}`, 202)
	projectJob := decode[core.ManagementJob](t, raw)
	assertRequest("GET", jobs+projectJob.ID, "", nil, 404)
	assertRequest("POST", imports+"/"+projectJob.ID+"/skills", "platform-cannot-apply", apply, 404)
	assertRequest("POST", jobs+projectJob.ID+"/cancellations", "platform-cannot-cancel", `{}`, 404)
	assertRequest("POST", project+"/management-jobs/"+projectJob.ID+"/cancellations", "project-cancel", `{}`, 202)
	ref := `{"id":"team-guide","platform_ref":{"id":"team-guide","revision_id":"` + public.RevisionID + `"}}`
	assertRequest("POST", project+"/skills", "attach-public", ref, 201)

	var archive bytes.Buffer
	zipped := zip.NewWriter(&archive)
	part, e := zipped.Create("SKILL.md")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = io.WriteString(part, "---\nname: guide\ndescription: Second public version\n---\nRead the revised guide."); e != nil {
		t.Fatal(e)
	}
	if e = zipped.Close(); e != nil {
		t.Fatal(e)
	}
	second := upload("upload-second-public", "guide.zip", archive.Bytes())
	run()
	secondApply := imports + "/" + second.ID + "/skills"
	assertRequest("POST", secondApply, "stale-public", `{"id":"team-guide","path":".","expected_version":2}`, 412)
	_, raw = assertRequest("POST", secondApply, "publish-second-public", `{"id":"team-guide","path":".","expected_version":1}`, 200)
	if !bytes.Contains(raw, []byte(`"description":"Second public version"`)) {
		t.Fatalf("unpublished update: %s", raw)
	}
	res, raw = assertRequest("POST", firstApply, "publish-first-public", apply, 201)
	if replay := decode[core.ControlResource](t, raw); res.Header.Get("Idempotency-Replayed") != "true" || replay.RevisionID != public.RevisionID {
		t.Fatalf("publication replay did not return the first revision: %s %v", raw, res.Header)
	}
	_, raw = assertRequest("GET", project+"/skills/team-guide", "", nil, 200)
	if !bytes.Contains(raw, []byte(`"description":"First public version"`)) {
		t.Fatalf("project changed without upgrading: %s", raw)
	}
}

func TestPublicSkillImportGitHubUsesPlatformJobAndRejectsProjectCredential(t *testing.T) {
	f := setupConfigured(t, provider(answer), func(c *config.Config) { c.Environment.DataRoot = t.TempDir() })
	const imports, jobs = "/admin/v1/skill-imports", "/admin/v1/management-jobs/"
	res, raw := f.request(t, "POST", imports, "key-a", "runtime", `{"repository":"acme/skills"}`)
	expect(t, res, raw, 403)
	res, raw = f.request(t, "POST", imports, "admin-key", "project-secret", `{"repository":"acme/skills","credential_ref":"secret:private-fixture"}`)
	expect(t, res, raw, 400)
	if bytes.Contains(raw, []byte("private-fixture")) {
		t.Fatalf("credential reference disclosed: %s", raw)
	}
	res, raw = f.request(t, "POST", imports, "admin-key", "public-github", `{"repository":"acme/skills","ref":"feature/slash","path":"skills"}`)
	expect(t, res, raw, 202)
	job := decode[core.ManagementJob](t, raw)
	res, raw = f.request(t, "GET", jobs+job.ID, "key-a", "", nil)
	expect(t, res, raw, 403)
	res, raw = f.request(t, "POST", jobs+job.ID+"/cancellations", "admin-key", "cancel-public", `{}`)
	expect(t, res, raw, 202)
	canceled := decode[core.ManagementJob](t, raw)
	if canceled.Status != "canceled" || canceled.ID != job.ID || res.Header.Get("Location") != jobs+job.ID {
		t.Fatalf("unexpected canceled job: %s %v", raw, res.Header)
	}
}
func TestSkillImportHTTPUploadPreviewApplyRestore(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	f := setupConfigured(t, provider(answer), func(c *config.Config) { c.Environment.DataRoot = root })
	md := []byte("---\nname: uploaded\ndescription: HTTP fixture\n---\nbody")
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	part, _ := z.Create("demo/SKILL.md")
	part.Write(md)
	z.Close()
	res, raw := skillMultipartRequest(t, f, "upload-zip", "skills.zip", b.Bytes(), false)
	expect(t, res, raw, 202)
	var job core.ManagementJob
	if e := json.Unmarshal(raw, &job); e != nil {
		t.Fatal(e)
	}
	if job.ID == "" || !strings.HasSuffix(res.Header.Get("Location"), "/management-jobs/"+job.ID) || bytes.Contains(raw, []byte("upload_id")) {
		t.Fatal(string(raw), res.Header)
	}
	res, raw = skillMultipartRequest(t, f, "upload-zip", "skills.zip", b.Bytes(), false)
	expect(t, res, raw, 202)
	if res.Header.Get("Idempotency-Replayed") != "true" {
		t.Fatal("missing replay")
	}
	m, e := control.New(t.Context(), f.store, f.cfg)
	if e != nil {
		t.Fatal(e)
	}
	worker := control.NewManagementWorker(m)
	worker.Handle("skill_import", m.RunSkillImport)
	if worked, e := worker.Once(t.Context()); e != nil || !worked {
		t.Fatal(worked, e)
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/management-jobs/"+job.ID, "admin-key", "", "")
	expect(t, res, raw, 200)
	if !bytes.Contains(raw, []byte(`"content_version"`)) || !bytes.Contains(raw, []byte(`"path":"demo"`)) {
		t.Fatal(string(raw))
	}
	res, raw = f.request(t, "POST", "/admin/v1/tenants/b/skill-imports/"+job.ID+"/skills", "admin-key", "cross", `{"path":"demo","id":"uploaded"}`)
	expect(t, res, raw, 404)
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/skill-imports/"+job.ID+"/skills", "key-a", "runtime", `{"path":"demo","id":"uploaded"}`)
	expect(t, res, raw, 403)
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/skill-imports/"+job.ID+"/skills", "admin-key", "apply", `{"path":"demo","id":"uploaded"}`)
	expect(t, res, raw, 201)
	var resource struct {
		RevisionID string `json:"revision_id"`
		Version    int64  `json:"version"`
	}
	json.Unmarshal(raw, &resource)
	if resource.Version != 1 || bytes.Contains(raw, []byte(f.cfg.Environment.DataRoot)) {
		t.Fatal(string(raw))
	}
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/skills/uploaded/restorations", "admin-key", "restore", `{"revision_id":"`+resource.RevisionID+`","expected_version":1}`)
	expect(t, res, raw, 200)
}
func TestSkillImportHTTPValidation(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	f := setupConfigured(t, provider(answer), func(c *config.Config) { c.Environment.DataRoot = root })
	md := []byte("---\nname: uploaded\ndescription: HTTP fixture\n---\nbody")
	res, raw := skillMultipartRequest(t, f, "duplicate", "SKILL.md", md, true)
	expect(t, res, raw, 400)
	res, raw = skillMultipartRequest(t, f, "single", "SKILL.md", md, false)
	expect(t, res, raw, 202)
	for _, tc := range []struct {
		key, body string
		status    int
	}{{"", `{"repository":"acme/skills"}`, 400}, {"unknown", `{"repository":"acme/skills","staging_path":"/tmp/evil"}`, 400}, {"raw-token", `{"repository":"acme/skills","credential_ref":"raw-private-token"}`, 400}, {"bad-host", `{"repository":"https://evil.invalid/a/b"}`, 400}, {"github", `{"repository":"acme/skills","ref":"feature/slash","path":"subdir"}`, 202}} {
		res, raw = f.request(t, "POST", "/admin/v1/tenants/a/skill-imports", "admin-key", tc.key, tc.body)
		expect(t, res, raw, tc.status)
		if bytes.Contains(raw, []byte("raw-private-token")) {
			t.Fatal("credential leaked")
		}
	}
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/skills/uploaded/restorations", "admin-key", "no-cas", `{"revision_id":"rev"}`)
	expect(t, res, raw, 400)
}
