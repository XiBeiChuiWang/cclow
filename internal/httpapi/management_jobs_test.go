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
