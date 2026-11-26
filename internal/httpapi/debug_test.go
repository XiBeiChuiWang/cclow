package httpapi_test

import (
	"bytes"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
)

func debugConversation(t *testing.T, f *fixture, key string) core.Conversation {
	t.Helper()
	res, b := f.request(t, "POST", "/admin/v1/tenants/a/debug/conversations", "admin-key", key, `{"agent_id":"agent","title":"工作台"}`)
	expect(t, res, b, 201)
	return decode[core.Conversation](t, b)
}
func TestDebugCannotTargetProduction(t *testing.T) {
	f := setup(t, provider(answer))
	prod := f.conversation(t, "key-a", "binding", "agent")
	res, b := f.request(t, "POST", "/admin/v1/tenants/a/debug/conversations/"+prod.ID+"/runs", "admin-key", "forged", `{"source_request_id":"forged","metadata":{"purpose":"debug"},"input":{"content":[{"type":"text","text":"hello"}]}}`)
	expect(t, res, b, 404)
	debug := debugConversation(t, f, "debug")
	if debug.BindingID != "_debug" || debug.Purpose != "debug" || debug.Access.Mode != "admin" {
		t.Fatalf("debug is not server-classified: %s %#v", b, debug)
	}
	res, b = f.request(t, "GET", "/v1/conversations/"+debug.ID, "key-a", "", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/debug/conversations/"+debug.ID+"/runs", "admin-key", "run", `{"source_request_id":"run","input":{"content":[{"type":"text","text":"hello"}]}}`)
	expect(t, res, b, 202)
	run := decode[core.Run](t, b)
	run = f.adminTerminal(t, run.ID)
	if run.Status != "succeeded" || run.Trigger != "debug" {
		t.Fatalf("debug bypassed engine: %#v", run)
	}
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/deliveries?run_id="+run.ID, "admin-key", "", nil)
	expect(t, res, b, 200)
	var page struct {
		Items []json.RawMessage `json:"items"`
	}
	json.Unmarshal(b, &page)
	if len(page.Items) != 0 {
		t.Fatal("debug created external delivery", string(b))
	}
}
func debugUpload(t *testing.T, f *fixture, conv, key string) (*http.Response, []byte) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, _ := writer.CreateFormFile("file", "notes.txt")
	io.WriteString(part, "workbench input")
	writer.WriteField("conversation_id", conv)
	writer.Close()
	req, _ := http.NewRequest("POST", f.url+"/admin/v1/tenants/a/debug/files", &buf)
	req.Header.Set("Authorization", "Bearer admin-key")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}
func TestDebugAttachmentsCannotCrossDomains(t *testing.T) {
	f := setup(t, provider(answer))
	a := debugConversation(t, f, "a")
	b := debugConversation(t, f, "b")
	prod := f.conversation(t, "key-a", "binding", "agent")
	res, raw := debugUpload(t, f, prod.ID, "prod-upload")
	expect(t, res, raw, 404)
	res, raw = debugUpload(t, f, a.ID, "debug-upload")
	expect(t, res, raw, 201)
	file := decode[core.InputFile](t, raw)
	for _, id := range []string{b.ID, prod.ID} {
		cmd := core.CreateRun{SourceRequestID: "cross", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: file.ID}}}}
		body, _ := json.Marshal(cmd)
		path := "/admin/v1/tenants/a/debug/conversations/" + id + "/runs"
		res, raw = f.request(t, "POST", path, "admin-key", "cross-"+id, json.RawMessage(body))
		expect(t, res, raw, 404)
	}
	res, raw = uploadFile(t, f, "key-a", "prod-file", "prod.txt", "business input", "")
	expect(t, res, raw, 201)
	business := decode[core.InputFile](t, raw)
	cmd, _ := json.Marshal(core.CreateRun{SourceRequestID: "business-file", Input: core.Input{Content: []core.ContentBlock{{Type: "file_ref", FileID: business.ID}}}})
	res, raw = f.request(t, "POST", "/admin/v1/tenants/a/debug/conversations/"+a.ID+"/runs", "admin-key", "business-into-debug", json.RawMessage(cmd))
	expect(t, res, raw, 404)
	res, raw = f.request(t, "DELETE", "/admin/v1/tenants/a/debug/files/"+business.ID, "admin-key", "delete-business", nil)
	expect(t, res, raw, 404)
}
