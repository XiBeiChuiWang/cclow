package httpapi_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestManagementCommandsDoNotReturnReadOnly304(t *testing.T) {
	f := controlFixture(t)
	req, _ := http.NewRequest("POST", f.url+"/admin/v1/secrets", strings.NewReader(`{"id":"condition","purpose":"model","value":"fixture-secret"}`))
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "condition")
	req.Header.Set("If-None-Match", `"v1"`)
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	expect(t, res, b, 201)
}
