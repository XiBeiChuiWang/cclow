package httpapi_test

import (
	"bytes"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIInventoryAdminBoundaryNoExecutionAndIdempotentCheck(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, "executed")
	os.MkdirAll(filepath.Join(root, "bin"), 0700)
	os.WriteFile(filepath.Join(root, "bin", "tool"), []byte("#!/bin/sh\ntouch '"+marker+"'\necho 'tool 1.2.3'\n"), 0700)
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Environment.EnabledDrivers = []string{"local"}
		for i := range c.Tenants {
			c.Tenants[i].Execution = nil
			c.Tenants[i].Environments = []config.EnvironmentProfile{{ID: "local", ExecutionConfig: core.ExecutionConfig{Driver: "local", CLIRoot: root}}}
		}
	})
	base := "/admin/v1/tenants/a/environments/local"
	res, raw := f.request(t, "GET", base+"/cli-tools", "key-a", "", "")
	expect(t, res, raw, 403)
	res, raw = f.request(t, "GET", base+"/cli-tools", "admin-key", "", "")
	expect(t, res, raw, 200)
	if !bytes.Contains(raw, []byte(`"status":"unchecked"`)) {
		t.Fatal(string(raw))
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("GET executed software")
	}
	res, raw = f.request(t, "POST", base+"/cli-checks", "admin-key", "inspect", `{}`)
	expect(t, res, raw, 202)
	var job core.ManagementJob
	json.Unmarshal(raw, &job)
	res, raw = f.request(t, "POST", base+"/cli-checks", "admin-key", "inspect", `{}`)
	expect(t, res, raw, 202)
	var again core.ManagementJob
	json.Unmarshal(raw, &again)
	if job.ID == "" || job.ID != again.ID {
		t.Fatal("duplicate check created", string(raw))
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/environments/missing/cli-tools", "admin-key", "", "")
	expect(t, res, raw, 404)
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/skills/missing/dependencies?environment_id=local", "admin-key", "", "")
	expect(t, res, raw, 404)
}
