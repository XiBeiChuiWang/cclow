package httpapi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func controlFixture(t *testing.T) *fixture {
	t.Setenv("CONTROL_PLATFORM_KEY", "admin-key")
	t.Setenv("CONTROL_MASTER_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32)))
	return setupConfigured(t, provider(answer), func(c *config.Config) {
		c.PlatformKeyEnv = "CONTROL_PLATFORM_KEY"
		c.MasterKeyEnv = "CONTROL_MASTER_KEY"
		c.Environment.DataRoot = t.TempDir()
		c.AccessKeys[2].Purpose = "app_runtime"
	})
}
func TestControlPurposeSecretsCASAndLiveConfig(t *testing.T) {
	f := controlFixture(t)
	res, b := f.request(t, "GET", "/admin/v1/tenants", "admin-key", "", "")
	expect(t, res, b, 200)
	res, b = f.request(t, "GET", "/admin/v1/tenants", "key-a", "", "")
	expect(t, res, b, 403)
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/model-profiles", "narrow", "", "")
	expect(t, res, b, 403)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/secrets", "admin-key", "create-secret", `{"id":"custom-key","purpose":"model","value":"never-return-this"}`)
	expect(t, res, b, 201)
	if strings.Contains(string(b), "never-return-this") {
		t.Fatal("secret value leaked")
	}
	res, b = f.request(t, "GET", "/admin/v1/tenants/b/secrets/custom-key", "admin-key", "", "")
	expect(t, res, b, 404)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/model-profiles", "admin-key", "create-model", `{"id":"custom","protocol":"openai_chat","model_id":"custom-model","endpoint":"http://example.local","api_key_env":"secret:custom-key"}`)
	expect(t, res, b, 201)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/model-profiles", "admin-key", "unsafe-env", `{"id":"unsafe","model_id":"bad","endpoint":"http://example.local","api_key_env":"CONTROL_MASTER_KEY"}`)
	expect(t, res, b, 400)
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/model-profiles/custom", "admin-key", "", "")
	expect(t, res, b, 200)
	tag := res.Header.Get("ETag")
	if tag == "" {
		t.Fatal("missing etag")
	}
	reqBody := []byte(`{"model_id":"updated"}`)
	request := func(match string) (int, []byte) {
		req, _ := http.NewRequest("PATCH", f.url+"/admin/v1/tenants/a/model-profiles/custom", bytes.NewReader(reqBody))
		req.Header.Set("Authorization", "Bearer admin-key")
		req.Header.Set("Content-Type", "application/merge-patch+json")
		req.Header.Set("Idempotency-Key", "patch-model")
		if match != "" {
			req.Header.Set("If-Match", match)
		}
		resp, e := f.client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, out
	}
	if status, _ := request(""); status != 428 {
		t.Fatal(status)
	}
	if status, b := request(tag); status != 200 {
		t.Fatal(status, string(b))
	}
	if status, b := request(tag); status != 200 {
		t.Fatal("idempotent stale retry", status, string(b))
	}
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/access-keys", "admin-key", "issue-runtime", `{"subject_id":"client","purpose":"app_runtime","allowed_agent_ids":["agent"]}`)
	expect(t, res, b, 201)
	var issued struct {
		Key string `json:"key"`
	}
	json.Unmarshal(b, &issued)
	if issued.Key == "" {
		t.Fatal(string(b))
	}
	res, b = f.request(t, "GET", "/v1/catalog/agents", issued.Key, "", "")
	expect(t, res, b, 200)
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/model-profiles", issued.Key, "", "")
	expect(t, res, b, 403)
}

func TestControlSecretRotationAndKeyRevocation(t *testing.T) {
	f := controlFixture(t)
	res, b := f.request(t, "POST", "/admin/v1/tenants/a/access-keys", "admin-key", "issue", `{"subject_id":"stable-client","purpose":"app_runtime"}`)
	expect(t, res, b, 201)
	var first struct {
		Key        string `json:"key"`
		Credential struct {
			ID        string `json:"id"`
			SubjectID string `json:"subject_id"`
		} `json:"credential"`
	}
	json.Unmarshal(b, &first)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/access-keys/"+first.Credential.ID+"/rotations", "admin-key", "rotate", `{"grace_seconds":0}`)
	expect(t, res, b, 201)
	var second struct {
		Key        string `json:"key"`
		Credential struct {
			ID        string `json:"id"`
			SubjectID string `json:"subject_id"`
		} `json:"credential"`
	}
	json.Unmarshal(b, &second)
	if second.Credential.SubjectID != first.Credential.SubjectID || second.Key == first.Key {
		t.Fatal("rotation changed identity or reused credential")
	}
	res, b = f.request(t, "GET", "/v1/info", first.Key, "", "")
	expect(t, res, b, 401)
	res, b = f.request(t, "GET", "/v1/info", second.Key, "", "")
	expect(t, res, b, 200)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/access-keys/"+second.Credential.ID+"/revocations", "admin-key", "revoke", `{}`)
	expect(t, res, b, 200)
	res, b = f.request(t, "GET", "/v1/info", second.Key, "", "")
	expect(t, res, b, 401)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/skills", "admin-key", "escape-skill", `{"id":"escape","path":"/etc"}`)
	expect(t, res, b, 400)
}

func TestSkillPatchReplaySurvivesLaterPathChanges(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	makeSkill := func(path string) {
		t.Helper()
		os.MkdirAll(path, 0700)
		if e := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("---\nname: example\ndescription: skill\n---\nRead docs."), 0600); e != nil {
			t.Fatal(e)
		}
	}
	makeSkill(filepath.Join(root, "original"))
	sum := sha256.Sum256([]byte("a"))
	managed := filepath.Join(root, "tenant-resources", hex.EncodeToString(sum[:]))
	makeSkill(filepath.Join(managed, "b"))
	makeSkill(filepath.Join(managed, "c"))
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.DataRoot = root
		c.Tenants[0].Skills = []core.SkillSource{{Alias: "example", Path: filepath.Join(root, "original")}}
	})
	res, b := f.request(t, "GET", "/admin/v1/tenants/a/skills/example", "admin-key", "", "")
	expect(t, res, b, 200)
	patch := func(path, key, tag string) (*http.Response, []byte) {
		req, _ := http.NewRequest("PATCH", f.url+"/admin/v1/tenants/a/skills/example", strings.NewReader(`{"path":"`+path+`"}`))
		req.Header.Set("Authorization", "Bearer admin-key")
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("If-Match", tag)
		req.Header.Set("Content-Type", "application/merge-patch+json")
		resp, e := f.client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}
	firstTag := res.Header.Get("ETag")
	res, b = patch("b", "patch-b", firstTag)
	expect(t, res, b, 200)
	firstResponse := string(b)
	res, b = patch("c", "patch-c", res.Header.Get("ETag"))
	expect(t, res, b, 200)
	os.RemoveAll(filepath.Join(managed, "b"))
	res, b = patch("b", "patch-b", firstTag)
	expect(t, res, b, 200)
	if string(b) != firstResponse || res.Header.Get("Idempotency-Replayed") != "true" {
		t.Fatal("replay changed", string(b))
	}
}

func TestNewProjectGetsLocalDefault(t *testing.T) {
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.EnabledDrivers = []string{"local"}
	})
	res, body := f.request(t, "POST", "/admin/v1/tenants", "admin-key", "create-local-project", `{"id":"new_project"}`)
	if res.StatusCode != 201 {
		t.Fatalf("new project: %d %s", res.StatusCode, body)
	}
	res, body = f.request(t, "GET", "/admin/v1/tenants/new_project/environments/default", "admin-key", "", nil)
	if res.StatusCode != 200 || !strings.Contains(string(body), `"driver":"local"`) {
		t.Fatalf("default environment: %d %s", res.StatusCode, body)
	}
}

func TestPublicSkillReferenceSurvivesPlatformUpdate(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"first", "second"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		markdown := "---\nname: report\ndescription: " + name + "\n---\nRead docs."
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
	res, b := f.request(t, "POST", "/admin/v1/tenants", "admin-key", "new-project", `{"id":"another"}`)
	expect(t, res, b, 201)
	res, b = f.request(t, "POST", "/admin/v1/skills", "admin-key", "publish-first", `{"id":"report","source_project":"a","source_skill":"first"}`)
	expect(t, res, b, 201)
	first := decode[core.ControlResource](t, b)
	attach := `{"id":"report","platform_ref":{"id":"report","revision_id":"` + first.RevisionID + `"}}`
	res, b = f.request(t, "POST", "/admin/v1/tenants/another/skills", "admin-key", "attach-report", attach)
	expect(t, res, b, 201)
	res, b = f.request(t, "GET", "/admin/v1/tenants/another/skills/report", "admin-key", "", nil)
	expect(t, res, b, 200)
	if !strings.Contains(string(b), `"description":"first"`) {
		t.Fatal(string(b))
	}
	req, _ := http.NewRequest("PATCH", f.url+"/admin/v1/skills/report", strings.NewReader(`{"source_skill":"second"}`))
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Idempotency-Key", "publish-second")
	req.Header.Set("If-Match", `"v1"`)
	req.Header.Set("Content-Type", "application/merge-patch+json")
	res, err := f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(res.Body)
	res.Body.Close()
	expect(t, res, b, 200)
	res, b = f.request(t, "GET", "/admin/v1/tenants/another/skills/report", "admin-key", "", nil)
	expect(t, res, b, 200)
	if !strings.Contains(string(b), `"description":"first"`) {
		t.Fatal("project changed without upgrade:", string(b))
	}
	req, _ = http.NewRequest("DELETE", f.url+"/admin/v1/skills/report", nil)
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Idempotency-Key", "retire-report")
	req.Header.Set("If-Match", `"v2"`)
	res, err = f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(res.Body)
	res.Body.Close()
	expect(t, res, b, 204)
	res, b = f.request(t, "GET", "/admin/v1/tenants/another/skills/report", "admin-key", "", nil)
	expect(t, res, b, 200)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/skills", "admin-key", "attach-retired-report", attach)
	expect(t, res, b, 409)
}

func TestSharedCLIInventoryUsesDeploymentRoot(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bin")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(dir, "report-cli")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nprintf 'report-cli 1.2.3\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.EnabledDrivers = []string{"local"}
		c.Environment.CLIRoot = root
	})
	res, b := f.request(t, "POST", "/admin/v1/cli-tools/checks", "admin-key", "scan", `{}`)
	expect(t, res, b, 200)
	res, b = f.request(t, "GET", "/admin/v1/cli-tools", "admin-key", "", nil)
	expect(t, res, b, 200)
	inventory := decode[core.CLIInventory](t, b)
	if inventory.CLIRoot != root || len(inventory.Items) != 1 || inventory.Items[0].Name != "report-cli" || inventory.Items[0].Version != "1.2.3" {
		t.Fatalf("unexpected shared inventory: %+v", inventory)
	}
}

func TestNullPublicSkillReferenceStillRequiresManagedPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: outside\ndescription: outside\n---\nRead docs."), 0600); err != nil {
		t.Fatal(err)
	}
	f := setupConfigured(t, provider(answer), func(c *config.Config) { c.Environment.DataRoot = t.TempDir() })
	res, b := f.request(t, "POST", "/admin/v1/tenants/a/skills", "admin-key", "unmanaged-skill",
		map[string]any{"id": "outside", "path": dir, "platform_ref": nil})
	expect(t, res, b, 400)
	if !strings.Contains(string(b), "INVALID_RESOURCE_PATH") {
		t.Fatal(string(b))
	}
}
