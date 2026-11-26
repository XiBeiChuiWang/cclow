package httpapi_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func skillMultipartRequest(t *testing.T, f *fixture, key, filename string, data []byte, duplicate bool) (*http.Response, []byte) {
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
	req, _ := http.NewRequest("POST", f.url+"/admin/v1/tenants/a/skill-imports", &b)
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
