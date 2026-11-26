package httpapi_test

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/httpapi"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"strings"
	"testing"
)

func TestCLIAuthHTTPPurposeBoundaryAndWriteOnlyCredentials(t *testing.T) {
	f := setup(t, provider(answer))
	base := "/admin/v1/tenants/a"
	res, body := f.request(t, "POST", base+"/cli-auth-providers", "key-a", "", `{"id":"p","kind":"static_env"}`)
	expect(t, res, body, 403)
	res, body = f.request(t, "POST", base+"/cli-auth-providers", "admin-key", core.NewID("key"), `{"id":"p","kind":"static_env"}`)
	expect(t, res, body, 201)
	res, body = f.request(t, "POST", base+"/cli-connections", "admin-key", core.NewID("key"), `{"provider_id":"p","mode":"user","user_id":"one","env":{"CLI_TOKEN":"private-secret-value"}}`)
	expect(t, res, body, 201)
	c := decode[core.CLIConnection](t, body)
	if strings.Contains(string(body), "private-secret-value") {
		t.Fatal("write-only credential returned")
	}
	res, body = f.request(t, "GET", base+"/cli-connections", "admin-key", core.NewID("key"), nil)
	expect(t, res, body, 200)
	if strings.Contains(string(body), "private-secret-value") {
		t.Fatal("write-only credential listed")
	}
	res, body = f.request(t, "GET", "/v1/cli-connections", "key-a", "", nil)
	expect(t, res, body, 403)
	res, body = f.request(t, "POST", "/v1/cli-connections", "key-a", "", `{"provider_id":"p","mode":"user","user_id":"one","env":{"CLI_TOKEN":"spoof"}}`)
	expect(t, res, body, 400)
	res, body = f.request(t, "POST", base+"/cli-connections/"+c.ID+"/revocations", "admin-key", core.NewID("key"), `{}`)
	expect(t, res, body, 200)
	if decode[core.CLIConnection](t, body).Status != "revoked" {
		t.Fatal(string(body))
	}
	res, body = f.request(t, "GET", "/connect/v1/sessions/nonexistent?token=unknown", "", "", nil)
	expect(t, res, body, 400)
}
func TestCLIAuthRuntimeOwnedConnections(t *testing.T) {
	f := setup(t, provider(answer))
	res, body := f.request(t, "POST", "/admin/v1/tenants/a/cli-auth-providers", "admin-key", core.NewID("key"), `{"id":"p","kind":"static_env"}`)
	expect(t, res, body, 201)
	resolver := &userAcceptanceIdentity{}
	resolver.current.Store("alice")
	h := httpapi.NewWithArtifacts(f.store, f.runtime, resolver, f.cfg, f.files)
	defer h.Engine.Close()
	request := func(method, path, payload string) (int, []byte) {
		var b *ut.Body
		if payload != "" {
			b = &ut.Body{Body: strings.NewReader(payload), Len: len(payload)}
		}
		r := ut.PerformRequest(h.Engine, method, path, b, ut.Header{Key: "Authorization", Value: "Bearer app"}, ut.Header{Key: "Content-Type", Value: "application/json"}, ut.Header{Key: "Idempotency-Key", Value: core.NewID("key")})
		return r.Code, r.Body.Bytes()
	}
	status, raw := request("POST", "/v1/cli-connections", `{"provider_id":"p","env":{"CLI_TOKEN":"alice-secret"}}`)
	if status != 201 {
		t.Fatal(status, string(raw))
	}
	alice := decode[core.CLIConnection](t, raw)
	resolver.current.Store("bob")
	status, raw = request("POST", "/v1/cli-connections", `{"provider_id":"p","env":{"CLI_TOKEN":"bob-secret"}}`)
	if status != 201 {
		t.Fatal(status, string(raw))
	}
	bob := decode[core.CLIConnection](t, raw)
	status, raw = request("GET", "/v1/cli-connections", "")
	page := decode[core.Page[core.CLIConnection]](t, raw)
	if status != 200 || len(page.Items) != 1 || page.Items[0].ID != bob.ID || bob.ID == alice.ID {
		t.Fatal(status, string(raw))
	}
	status, raw = request("POST", "/v1/cli-connections/"+alice.ID+"/revocations", `{}`)
	if status != 404 {
		t.Fatal(status, string(raw))
	}
	status, raw = request("POST", "/admin/v1/tenants/a/cli-auth-providers", `{"id":"hijack","kind":"static_env"}`)
	if status != 403 {
		t.Fatal(status, string(raw))
	}
}
