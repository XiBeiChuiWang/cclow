package httpapi_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/httpapi"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckHTTPPurposeIdempotencyCancellationAndCache(t *testing.T) {
	f := controlFixture(t)
	_, raw := f.request(t, "GET", "/admin/v1/tenants/a/model-profiles", "admin-key", "", "")
	var page struct {
		Items []struct {
			ID string `json:"id"`
		}
	}
	json.Unmarshal(raw, &page)
	if len(page.Items) != 1 {
		t.Fatal(string(raw))
	}
	id := page.Items[0].ID
	res, raw := f.request(t, "POST", "/admin/v1/tenants/a/model-profiles/"+id+"/checks", "admin-key", "check", `{}`)
	expect(t, res, raw, 202)
	var op struct {
		ID string `json:"id"`
	}
	json.Unmarshal(raw, &op)
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/model-profiles/"+id+"/checks", "admin-key", "check", `{}`)
	expect(t, res, raw, 202)
	if res.Header.Get("Idempotency-Replayed") != "true" {
		t.Fatal("missing replay")
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/operations/"+op.ID, "narrow", "", "")
	expect(t, res, raw, 403)
	res, raw = f.request(t, "GET", "/admin/v1/tenants/b/operations/"+op.ID, "admin-key", "", "")
	expect(t, res, raw, 404)
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/operations/"+op.ID+"/cancellations", "admin-key", "cancel", `{}`)
	expect(t, res, raw, 202)
	if !strings.Contains(string(raw), `"status":"canceled"`) {
		t.Fatal(string(raw))
	}
}
func TestCORSAndOperatorMetrics(t *testing.T) {
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.CORSOrigins = []string{"https://docs.example.com"}
		c.PlatformKeyEnv = "METRIC_PLATFORM"
		t.Setenv("METRIC_PLATFORM", "operator")
	})
	req, _ := http.NewRequest("OPTIONS", f.url+"/v1/conversations", nil)
	req.Header.Set("Origin", "https://docs.example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type,idempotency-key")
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != "https://docs.example.com" {
		t.Fatal(res.StatusCode, res.Header)
	}
	req, _ = http.NewRequest("GET", f.url+"/healthz", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	res, e = f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal(res.StatusCode)
	}
	res, raw := f.request(t, "GET", "/metrics", "key-a", "", "")
	expect(t, res, raw, 403)
	res, raw = f.request(t, "GET", "/metrics", "operator", "", "")
	expect(t, res, raw, 200)
	if !strings.Contains(string(raw), "cclow_runs") || strings.Contains(string(raw), "tenant_id") {
		t.Fatal(string(raw))
	}
	req, _ = http.NewRequest("OPTIONS", f.url+"/v1/runs", nil)
	req.Header.Set("Origin", "https://docs.example.com")
	req.Header.Set("Access-Control-Request-Method", "TRACE")
	res, e = f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 403 {
		t.Fatal(res.StatusCode, string(b))
	}
}

func TestSkillCatalogReportsContentManifestWithoutHostPath(t *testing.T) {
	root := t.TempDir()
	skill := filepath.Join(root, "example")
	os.Mkdir(skill, 0700)
	os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: example\ndescription: useful skill\n---\nRead docs."), 0600)
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.DataRoot = root
		c.Tenants[0].Skills = []core.SkillSource{{Path: skill, Alias: "example"}}
	})
	res, raw := f.request(t, "GET", "/admin/v1/tenants/a/skills/example", "admin-key", "", "")
	expect(t, res, raw, 200)
	if !strings.Contains(string(raw), `"content_version"`) || !strings.Contains(string(raw), "SKILL.md") || strings.Contains(string(raw), root) {
		t.Fatal(string(raw))
	}
}

type runtimeIdentity struct{}

func (runtimeIdentity) Resolve(context.Context, string) (core.Principal, error) {
	return core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "custom"}, nil
}
func TestIdentityExtensionDefaultsToRuntimePurpose(t *testing.T) {
	f := setup(t, provider(answer))
	raw, _ := json.Marshal(f.cfg)
	var cfg config.Config
	json.Unmarshal(raw, &cfg)
	h := httpapi.New(f.store, f.runtime, runtimeIdentity{}, &cfg)
	defer h.Engine.Close()
	r := ut.PerformRequest(h.Engine, "GET", "/admin/v1/tenants/a/model-profiles", nil, ut.Header{Key: "Authorization", Value: "Bearer custom"})
	if r.Code != 403 {
		t.Fatal(r.Code, r.Body.String())
	}
	r = ut.PerformRequest(h.Engine, "GET", "/v1/info", nil, ut.Header{Key: "Authorization", Value: "Bearer custom"})
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
}
