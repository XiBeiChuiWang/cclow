package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPlatformModelsExplicitScopeAndProjectSelection(t *testing.T) {
	f := controlFixture(t)
	res, body := f.request(t, "POST", "/admin/v1/secrets", "admin-key", "shared-secret", `{"id":"vendor","purpose":"model","value":"shared-private-value"}`)
	expect(t, res, body, 201)
	if strings.Contains(string(body), "shared-private-value") {
		t.Fatal("platform credential leaked")
	}
	res, body = f.request(t, "POST", "/admin/v1/model-profiles", "admin-key", "shared-model", `{"id":"m","protocol":"openai_chat","model_id":"shared-model","endpoint":"http://localhost","credential_ref":{"scope":"platform","id":"vendor"}}`)
	expect(t, res, body, 201)
	res, body = f.request(t, "GET", "/admin/v1/tenants/a/available-models?limit=100", "admin-key", "", nil)
	expect(t, res, body, 200)
	var page struct {
		Items []struct {
			ID    string `json:"id"`
			Scope string `json:"scope"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, m := range page.Items {
		if m.ID == "m" {
			found[m.Scope] = true
		}
	}
	if !found["platform"] || !found["project"] {
		t.Fatalf("same model ID lost its explicit scope: %s", body)
	}
	res, body = f.request(t, "POST", "/admin/v1/tenants/a/agents", "admin-key", "public-agent", `{"id":"public-assistant","model_ref":{"scope":"platform","id":"m"}}`)
	expect(t, res, body, 201)
	res, body = f.request(t, "POST", "/admin/v1/tenants/b/agents", "admin-key", "public-agent-b", `{"id":"public-assistant","model_ref":{"scope":"platform","id":"m"}}`)
	expect(t, res, body, 201)
	res, body = f.request(t, "POST", "/admin/v1/tenants/a/available-models/platform/m/checks", "admin-key", "public-check", `{}`)
	expect(t, res, body, 202)
	var operation struct {
		ID     string `json:"id"`
		Tenant string `json:"tenant_id"`
	}
	if err := json.Unmarshal(body, &operation); err != nil || operation.Tenant != "a" {
		t.Fatalf("public check was not project-scoped: %s %v", body, err)
	}
	res, body = f.request(t, "GET", "/admin/v1/model-profiles/m", "admin-key", "", nil)
	expect(t, res, body, 200)
	req := newManagementMutation(t, f, "DELETE", "/admin/v1/model-profiles/m", res.Header.Get("ETag"), "retire-in-use", "")
	expect(t, req.response, req.body, 409)
}

func TestPlatformModelCredentialScopeDoesNotBorrowProjectSecrets(t *testing.T) {
	f := controlFixture(t)
	res, body := f.request(t, "POST", "/admin/v1/secrets", "admin-key", "wrong-purpose", `{"id":"cli","purpose":"cli","value":"hidden"}`)
	expect(t, res, body, 400)
	res, body = f.request(t, "POST", "/admin/v1/tenants/a/secrets", "admin-key", "project-secret", `{"id":"vendor","purpose":"model","value":"project-private"}`)
	expect(t, res, body, 201)
	res, body = f.request(t, "POST", "/admin/v1/model-profiles", "admin-key", "wrong-scope", `{"id":"m","protocol":"openai_chat","model_id":"x","endpoint":"http://localhost","credential_ref":{"scope":"project","id":"vendor"}}`)
	expect(t, res, body, 400)
	res, body = f.request(t, "POST", "/admin/v1/tenants/a/model-profiles", "admin-key", "borrow-public-secret", `{"id":"borrow","protocol":"openai_chat","model_id":"x","endpoint":"http://localhost","credential_ref":{"scope":"platform","id":"vendor"}}`)
	expect(t, res, body, 400)
}

type managementResponse struct {
	response *http.Response
	body     []byte
}

func newManagementMutation(t *testing.T, f *fixture, method, path, tag, key, body string) managementResponse {
	t.Helper()
	req, err := http.NewRequest(method, f.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("If-Match", tag)
	if method == "PATCH" {
		req.Header.Set("Content-Type", "application/merge-patch+json")
	}
	res, err := f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return managementResponse{res, raw}
}
