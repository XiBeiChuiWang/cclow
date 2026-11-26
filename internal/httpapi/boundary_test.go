package httpapi_test

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"testing"
)

func TestBoundaryCredentialMatrix(t *testing.T) {
	f := setup(t, provider(answer))
	for _, tc := range []struct {
		path, key string
		status    int
	}{
		{"/v1/info", "key-a", 200},
		{"/v1/info", "admin-key", 403},
		{"/admin/v1/tenants", "key-a", 403},
		{"/admin/v1/tenants", "admin-key", 200},
		{"/admin/v1/tenants/a/runs", "admin-key", 200},
		{"/admin/v1/tenants/a/runs", "key-a", 403},
		{"/admin/v1/tenants", "", 401},
	} {
		t.Run(tc.path+"/"+tc.key, func(t *testing.T) {
			res, body := f.request(t, "GET", tc.path, tc.key, "", "")
			expect(t, res, body, tc.status)
		})
	}
}
func TestRetiredManagementPathsGone(t *testing.T) {
	f := setup(t, provider(answer))
	for _, path := range []string{"/v1/config/agents", "/v1/schedules", "/v1/deliveries", "/v1/workspaces", "/v1/operations"} {
		res, body := f.request(t, "GET", path, "key-a", "", "")
		expect(t, res, body, 410)
	}
}
func TestAdminObjectProjectMismatch(t *testing.T) {
	f := setup(t, provider(answer))
	conv := f.conversation(t, "key-a", "binding", "agent").ID
	res, body := f.request(t, "GET", "/admin/v1/tenants/b/conversations/"+conv, "admin-key", "", "")
	expect(t, res, body, 404)
	res, body = f.request(t, "GET", "/admin/v1/tenants/a/conversations/"+conv, "admin-key", "", "")
	expect(t, res, body, 200)
	// Management can observe production, but a generic management submit route does not exist.
	res, body = f.request(t, "POST", "/admin/v1/tenants/a/conversations/"+conv+"/runs", "admin-key", "test", `{"source_request_id":"test","input":{"content":[{"type":"text","text":"hello"}]}}`)
	if res.StatusCode != 404 && res.StatusCode != 405 {
		t.Fatalf("unexpected generic management submit endpoint: %d %s", res.StatusCode, body)
	}
}
func TestRuntimeCatalogOnlyAPIBindings(t *testing.T) {
	f := setupConfigured(t, provider(answer), func(c *config.Config) {
		c.Tenants[0].Bindings = append(c.Tenants[0].Bindings, config.Binding{ID: "inbound", Kind: "webhook", AgentID: "agent", Webhook: &core.WebhookIngress{Keys: map[string]string{"v1": "INBOUND_SIGNING_KEY"}}})
	})
	res, body := f.request(t, "GET", "/v1/catalog/agents", "key-a", "", "")
	expect(t, res, body, 200)
	var result struct {
		Items []struct {
			BindingIDs []string `json:"binding_ids"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	for _, agent := range result.Items {
		for _, id := range agent.BindingIDs {
			if id == "inbound" {
				t.Fatal("protocol binding was exposed as a callable C API entry")
			}
		}
	}
}

func TestAdminLocationStaysInManagementDomain(t *testing.T) {
	f := setup(t, provider(answer))
	res, body := f.request(t, "POST", "/admin/v1/tenants/a/model-profiles", "admin-key", "new-model", `{"id":"extra","protocol":"openai_chat","endpoint":"http://localhost","model_id":"test","api_key_env":"TEST_MODEL"}`)
	expect(t, res, body, 201)
	if res.Header.Get("Location") != "/admin/v1/tenants/a/model-profiles/extra" {
		t.Fatalf("management Location points to another interface domain: %s", res.Header.Get("Location"))
	}
}
func TestMessageCursorCannotCrossDomains(t *testing.T) {
	f := setup(t, provider(answer))
	conv := f.conversation(t, "key-a", "binding", "agent")
	run := f.submit(t, conv, "key-a", "messages")
	f.terminal(t, run.ID)
	res, body := f.request(t, "GET", "/admin/v1/tenants/a/conversations/"+conv.ID+"/messages?limit=1", "admin-key", "", nil)
	expect(t, res, body, 200)
	var page struct {
		NextCursor string `json:"next_cursor"`
	}
	if err := json.Unmarshal(body, &page); err != nil || page.NextCursor == "" {
		t.Fatal("missing management pagination", err)
	}
	res, body = f.request(t, "GET", "/v1/conversations/"+conv.ID+"/messages?cursor="+page.NextCursor, "key-a", "", nil)
	expect(t, res, body, 400)
}
func TestRuntimeViewDoesNotExposeManagementOwnership(t *testing.T) {
	f := setup(t, provider(answer))
	conv := f.conversation(t, "key-a", "binding", "agent")
	res, body := f.request(t, "GET", "/v1/conversations/"+conv.ID, "key-a", "", nil)
	expect(t, res, body, 200)
	var view map[string]any
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	if _, ok := view["access"]; ok {
		t.Fatal("runtime response exposes management-only ownership policy")
	}
	res, body = f.request(t, "GET", "/admin/v1/tenants/a/conversations/"+conv.ID, "admin-key", "", nil)
	expect(t, res, body, 200)
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	if _, ok := view["access"]; !ok {
		t.Fatal("management observation lacks ownership classification")
	}
}

func TestManagementInfoReportsEffectiveDeploymentDrivers(t *testing.T) {
	f := setup(t, provider(answer))
	res, b := f.request(t, "GET", "/admin/v1/info", "admin-key", "", nil)
	expect(t, res, b, 200)
	var info struct {
		Drivers []string `json:"enabled_execution_drivers"`
	}
	if e := json.Unmarshal(b, &info); e != nil {
		t.Fatal(e)
	}
	if len(info.Drivers) != 1 || info.Drivers[0] != "docker" {
		t.Fatalf("deployment defaults were not reported: %s", b)
	}
}
