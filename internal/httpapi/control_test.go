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
