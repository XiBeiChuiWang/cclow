package httpapi_test

import (
	"bytes"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"testing"
)

func TestCLIInstallationHTTPQueueCancellationAndTenantIsolation(t *testing.T) {
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.DataRoot = t.TempDir()
		c.Environment.EnabledDrivers = []string{"local"}
		for i := range c.Tenants {
			c.Tenants[i].Execution = nil
			c.Tenants[i].Environments = []config.EnvironmentProfile{{ID: "local", ExecutionConfig: core.ExecutionConfig{Driver: "local"}}}
		}
	})
	path := "/admin/v1/tenants/a/cli-installations"
	request := `{"id":"tool","environment_id":"local","kind":"command","install_command":["/bin/sh","-c","true"],"executable":"bin/tool"}`
	res, raw := f.request(t, "POST", path, "key-a", "runtime", request)
	expect(t, res, raw, 403)
	res, raw = f.request(t, "POST", path, "admin-key", "install", request)
	expect(t, res, raw, 202)
	var job core.ManagementJob
	if e := json.Unmarshal(raw, &job); e != nil {
		t.Fatal(e)
	}
	if !bytes.HasSuffix([]byte(res.Header.Get("Location")), []byte("/management-jobs/"+job.ID)) || bytes.Contains(raw, []byte("install_command")) || bytes.Contains(raw, []byte("Request")) {
		t.Fatal(string(raw), res.Header)
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/b/management-jobs/"+job.ID, "admin-key", "", "")
	expect(t, res, raw, 404)
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/management-jobs/"+job.ID+"/cancellations", "admin-key", "cancel", `{}`)
	expect(t, res, raw, 202)
	if !bytes.Contains(raw, []byte(`"status":"canceled"`)) {
		t.Fatal(string(raw))
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/management-jobs", "admin-key", "", "")
	expect(t, res, raw, 200)
	if !bytes.Contains(raw, []byte(job.ID)) {
		t.Fatal(string(raw))
	}
}

func TestSharedCLIInstallationHTTPRequiresAdminAndQueuesIdempotently(t *testing.T) {
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.DataRoot = t.TempDir()
		c.Environment.EnabledDrivers = []string{"local"}
	})
	const path = "/admin/v1/cli-installations"
	const request = `{"id":"lark-cli","version":"1.0.100"}`
	res, raw := f.request(t, "POST", path, "key-a", "install", request)
	expect(t, res, raw, 403)
	res, raw = f.request(t, "POST", path, "admin-key", "", request)
	expect(t, res, raw, 400)
	for _, invalid := range []string{
		`{"id":"anything-else"}`,
		`{"id":"lark-cli","version":"^1.0.100"}`,
		`{"id":"lark-cli","version":"https://example.test/install"}`,
		`{"id":"lark-cli","install_command":["/bin/sh"]}`,
	} {
		res, raw = f.request(t, "POST", path, "admin-key", "invalid", invalid)
		expect(t, res, raw, 400)
	}
	res, raw = f.request(t, "POST", path, "admin-key", "install", request)
	expect(t, res, raw, 202)
	job := decode[core.ManagementJob](t, raw)
	location := res.Header.Get("Location")
	if job.ID == "" || job.TenantID != "" || job.Kind != "cli_install_shared" || job.Status != "queued" || location != "/admin/v1/management-jobs/"+job.ID {
		t.Fatalf("unexpected platform job: %+v, Location=%q", job, location)
	}
	res, raw = f.request(t, "POST", path, "admin-key", "install", request)
	expect(t, res, raw, 202)
	if again := decode[core.ManagementJob](t, raw); again.ID != job.ID {
		t.Fatalf("replay created another job: %s", raw)
	}
	res, raw = f.request(t, "POST", path, "admin-key", "install", `{"id":"lark-cli","version":"1.0.99"}`)
	expect(t, res, raw, 409)
	res, raw = f.request(t, "GET", location, "admin-key", "", nil)
	expect(t, res, raw, 200)
	res, raw = f.request(t, "GET", "/admin/v1/management-jobs?limit=20", "admin-key", "", nil)
	expect(t, res, raw, 200)
	page := decode[core.Page[core.ManagementJob]](t, raw)
	if len(page.Items) != 1 || page.Items[0].ID != job.ID {
		t.Fatalf("public job not visible in history: %s", raw)
	}
	res, raw = f.request(t, "GET", "/admin/v1/management-jobs", "key-a", "", nil)
	expect(t, res, raw, 403)
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/management-jobs/"+job.ID, "admin-key", "", nil)
	expect(t, res, raw, 404)
}
