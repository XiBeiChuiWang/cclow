package httpapi_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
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

func TestDebugReasoningSummaryStaysInAdminDiagnostics(t *testing.T) {
	providerReady := make(chan struct{})
	release := make(chan struct{})
	f := setupConfigured(t, provider(func(ctx context.Context, request core.ModelRequest, emit func(core.Delta)) (core.ModelResponse, error) {
		if request.Debug {
			emit(core.Delta{Type: "reasoning_summary.delta", Text: "Check the numbers."})
			close(providerReady)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		return core.ModelResponse{Text: "Done.", FinishReason: "stop", Reasoning: "private-raw-reasoning", ReasoningSummary: "Check the numbers.", ReasoningTokens: 42}, nil
	}), func(cfg *config.Config) {
		profile := &cfg.Tenants[0].Models[0]
		profile.Protocol = "openai_responses"
		profile.Parameters = map[string]json.RawMessage{"reasoning": json.RawMessage(`{"effort":"medium","summary":"detailed"}`)}
	})
	debug := debugConversation(t, f, "reasoning-debug")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "GET", f.url+"/admin/v1/tenants/a/conversations/"+debug.ID+"/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer admin-key")
	stream, err := f.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	res, raw := f.request(t, "POST", "/admin/v1/tenants/a/debug/conversations/"+debug.ID+"/runs", "admin-key", "reasoning-run", `{"source_request_id":"reasoning-run","input":{"content":[{"type":"text","text":"Review totals"}]}}`)
	expect(t, res, raw, 202)
	run := decode[core.Run](t, raw)
	select {
	case <-providerReady:
	case <-ctx.Done():
		t.Fatal("debug request did not request a summary")
	}
	scan := bufio.NewScanner(stream.Body)
	summary := false
	for scan.Scan() {
		line := scan.Text()
		if strings.Contains(line, "reasoning_summary.delta") {
			summary = true
		}
		if summary && strings.Contains(line, "Check the numbers.") {
			break
		}
	}
	close(release)
	if !summary || scan.Err() != nil {
		t.Fatalf("unavailable debug summary stream: %v", scan.Err())
	}
	run = f.adminTerminal(t, run.ID)
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/runs/"+run.ID+"/model-attempts", "admin-key", "", nil)
	expect(t, res, raw, 200)
	page := decode[core.Page[core.ModelAttemptView]](t, raw)
	if len(page.Items) != 1 || page.Items[0].ReasoningSummary != "Check the numbers." || page.Items[0].ReasoningTokens != 42 || strings.Contains(string(raw), "private-raw-reasoning") {
		t.Fatalf("unsafe or incomplete debug model view: %s", raw)
	}
	if page.Items[0].ReasoningSummaryStatus != "requested" {
		t.Fatalf("debug model view did not show that a summary was requested: %s", raw)
	}
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/conversations/"+debug.ID+"/messages", "admin-key", "", nil)
	expect(t, res, raw, 200)
	messages := decode[core.Page[core.Message]](t, raw)
	if len(messages.Items) != 2 || messages.Items[1].Role != "assistant" || messages.Items[1].ID == "" || page.Items[0].MessageID != messages.Items[1].ID {
		t.Fatalf("reasoning summary anchor %q did not match the persisted assistant message: %s", page.Items[0].MessageID, raw)
	}
	res, raw = f.request(t, "GET", "/v1/conversations/"+debug.ID, "key-a", "", nil)
	expect(t, res, raw, 404)
	prod := f.conversation(t, "key-a", "binding", "agent")
	business := f.submit(t, prod, "key-a", "ordinary-run")
	f.terminal(t, business.ID)
	res, raw = f.request(t, "GET", "/admin/v1/tenants/a/runs/"+business.ID+"/model-attempts", "admin-key", "", nil)
	expect(t, res, raw, 200)
	if strings.Contains(string(raw), "Check the numbers.") || strings.Contains(string(raw), "private-raw-reasoning") ||
		strings.Contains(string(raw), "reasoning_summary_status") {
		t.Fatalf("business attempt exposed private data: %s", raw)
	}
}
