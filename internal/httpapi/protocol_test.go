package httpapi_test

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"testing"
)

func TestConditionalManagementReadsAndInputRanges(t *testing.T) {
	f := controlFixture(t)
	res, b := f.request(t, "GET", "/admin/v1/tenants/a/agents/agent", "admin-key", "", nil)
	expect(t, res, b, 200)
	req, _ := http.NewRequest("GET", f.url+"/admin/v1/tenants/a/agents/agent", nil)
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("If-None-Match", res.Header.Get("ETag"))
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 304 {
		t.Fatalf("configuration ignored If-None-Match: %d", res.StatusCode)
	}
	res, b = uploadFile(t, f, "key-a", "range-file", "notes.txt", "0123456789", "")
	expect(t, res, b, 201)
	file := decode[core.InputFile](t, b)
	for _, prefix := range []struct{ path, key string }{{"/v1", "key-a"}, {"/admin/v1/tenants/a", "admin-key"}} {
		req, _ = http.NewRequest("GET", f.url+prefix.path+"/files/"+file.ID+"/content", nil)
		req.Header.Set("Authorization", "Bearer "+prefix.key)
		req.Header.Set("Range", "bytes=2-5")
		res, e = f.client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		b, _ = io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 206 || string(b) != "2345" || res.Header.Get("Content-Range") != "bytes 2-5/10" {
			t.Fatalf("input file Range failed: %d %s", res.StatusCode, b)
		}
	}
}
func TestKeysPaginateAndRevocationsReplay(t *testing.T) {
	f := controlFixture(t)
	res, b := f.request(t, "GET", "/admin/v1/tenants/a/access-keys?limit=1", "admin-key", "", nil)
	expect(t, res, b, 200)
	page := decode[core.Page[core.AccessCredential]](t, b)
	if len(page.Items) != 1 || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("keys did not paginate: %s", b)
	}
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/access-keys?limit=1&cursor="+page.NextCursor, "admin-key", "", nil)
	expect(t, res, b, 200)
	second := decode[core.Page[core.AccessCredential]](t, b)
	if len(second.Items) != 1 || second.Items[0].ID == page.Items[0].ID {
		t.Fatal("credential page repeated")
	}
	id := page.Items[0].ID
	var first []byte
	for i := 0; i < 2; i++ {
		res, b = f.request(t, "POST", "/admin/v1/tenants/a/access-keys/"+id+"/revocations", "admin-key", "revoke", `{}`)
		expect(t, res, b, 200)
		if i == 0 {
			first = append([]byte(nil), b...)
		} else {
			if res.Header.Get("Idempotency-Replayed") != "true" || string(first) != string(b) {
				t.Fatal("revocation did not replay original response")
			}
		}
	}
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/validations", "admin-key", "", `{}`)
	expect(t, res, b, 200)
}

func TestNewAgentWritesRequireExplicitModelScope(t *testing.T) {
	f := controlFixture(t)
	for i, body := range []string{`{"id":"legacy","model_profile_id":"m"}`, `{"id":"ambiguous","model_ref":{"id":"m"}}`, `{"id":"empty"}`} {
		res, b := f.request(t, "POST", "/admin/v1/tenants/a/agents", "admin-key", []string{"legacy", "ambiguous", "empty"}[i], body)
		expect(t, res, b, 400)
	}
}
