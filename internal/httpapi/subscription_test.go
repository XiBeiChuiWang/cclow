package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestExpiredCredentialClosesSSEWithoutCancellingRun(t *testing.T) {
	f := controlFixture(t)
	expires := time.Now().Add(2 * time.Second).UTC()
	raw, _ := json.Marshal(map[string]any{"subject_id": "expiring", "purpose": "app_runtime", "expires_at": expires})
	res, b := f.request(t, "POST", "/admin/v1/tenants/a/access-keys", "admin-key", "expiring", json.RawMessage(raw))
	expect(t, res, b, 201)
	var issued struct {
		Key string `json:"key"`
	}
	json.Unmarshal(b, &issued)
	conv := f.conversation(t, issued.Key, "binding", "agent")
	run := f.submit(t, conv, issued.Key, "expiry-run")
	req, _ := http.NewRequest("GET", f.url+"/v1/conversations/"+conv.ID+"/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+issued.Key)
	client := http.Client{Timeout: 12 * time.Second}
	stream, e := client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer stream.Body.Close()
	body, e := io.ReadAll(stream.Body)
	if e != nil || !strings.Contains(string(body), "AUTHENTICATION_EXPIRED") {
		t.Fatalf("expired stream remained open: %v %s", e, body)
	}
	done := f.adminTerminal(t, run.ID)
	if done.Status != "succeeded" || done.CancelRequested {
		t.Fatalf("subscription expiry cancelled durable Run: %#v", done)
	}
}
