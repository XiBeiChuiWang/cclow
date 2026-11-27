package model_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/model"
)

func responsesRequest(endpoint string) core.ModelRequest {
	r := request(endpoint)
	r.Config.ID = "openai"
	r.Config.Protocol = "openai_responses"
	r.Config.ModelID = "gpt-6.1-sol"
	r.Config.MaxOutputTokens = 16384
	r.Config.Parameters = map[string]json.RawMessage{"reasoning": json.RawMessage(`{"effort":"medium"}`)}
	return r
}

func responseEvent(w http.ResponseWriter, typ string, fields map[string]any) {
	fields["type"] = typ
	b, _ := json.Marshal(fields)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, b)
}

func completeResponse(w http.ResponseWriter, output string) {
	responseEvent(w, "response.completed", map[string]any{"response": map[string]any{"id": "resp_one", "status": "completed", "output": json.RawMessage(output), "usage": map[string]int{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15}}})
}

const responseText = `[{"type":"message","id":"msg_one","status":"completed","role":"assistant","content":[{"type":"output_text","text":"hello"}]}]`

func TestResponsesToolRoundTripPreservesOrderedReasoning(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Input []json.RawMessage `json:"input"`
			Tools []struct {
				Type       string          `json:"type"`
				Name       string          `json:"name"`
				Strict     *bool           `json:"strict"`
				Parameters json.RawMessage `json:"parameters"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Tools) != 1 || body.Tools[0].Name != "read_file" || body.Tools[0].Type != "function" || body.Tools[0].Strict == nil || *body.Tools[0].Strict {
			t.Errorf("wrong tool declarations: %#v", body.Tools)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			completeResponse(w, `[{"type":"reasoning","id":"rs1","summary":[],"encrypted_content":"private-ciphertext"},{"type":"function_call","id":"fc1","call_id":"call1","name":"read_file","arguments":"{\"path\":\"a.txt\"}","status":"completed"}]`)
		} else {
			var items []map[string]any
			for _, raw := range body.Input {
				var item map[string]any
				_ = json.Unmarshal(raw, &item)
				items = append(items, item)
			}
			if len(items) != 4 || items[1]["type"] != "reasoning" || items[1]["encrypted_content"] != "private-ciphertext" || items[2]["call_id"] != "call1" || items[3]["type"] != "function_call_output" || items[3]["call_id"] != "call1" || items[3]["output"] != "file contents" {
				t.Errorf("lost continuation: %#v", items)
			}
			completeResponse(w, responseText)
		}
	}))
	defer srv.Close()
	req := responsesRequest(srv.URL + "/v1/responses")
	req.Tools = []core.ToolDefinition{{Name: "read_file", Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"optional":{"type":"string"}},"required":["path"]}`)}}
	client := model.New(srv.Client())
	first, err := client.Generate(t.Context(), req, nil)
	if err != nil || len(first.ToolCalls) != 1 || first.FinishReason != "tool_calls" || !strings.Contains(string(first.ModelState), "private-ciphertext") {
		t.Fatal(first, err)
	}
	req.Messages = append(req.Messages, core.ModelMessage{Role: "assistant", ToolCalls: first.ToolCalls, ModelState: first.ModelState}, core.ModelMessage{Role: "tool", ToolCallID: "call1", Content: "file contents"})
	out, err := client.Generate(t.Context(), req, nil)
	if err != nil || out.Text != "hello" || calls != 2 {
		t.Fatal(out, err, calls)
	}
}

func TestResponsesStateDoesNotCrossModelConfiguration(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	var leaked bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		leaked = strings.Contains(string(body["input"]), "private-ciphertext")
		w.Header().Set("Content-Type", "text/event-stream")
		completeResponse(w, responseText)
	}))
	defer srv.Close()
	for _, change := range []string{"profile", "endpoint", "model"} {
		t.Run(change, func(t *testing.T) {
			req := responsesRequest(srv.URL)
			state, _ := json.Marshal(map[string]any{"profile_id": req.Config.ID, "model_id": req.Config.ModelID, "endpoint": req.Config.Endpoint, "output": []any{map[string]any{"type": "reasoning", "encrypted_content": "private-ciphertext"}}})
			req.Messages = append(req.Messages, core.ModelMessage{Role: "assistant", Content: "old answer", ModelState: state})
			switch change {
			case "profile":
				req.Config.ID = "other"
			case "endpoint":
				req.Config.Endpoint += "/v1"
			case "model":
				req.Config.ModelID = "other"
			}
			if _, err := model.New(srv.Client()).Generate(t.Context(), req, nil); err != nil || leaked {
				t.Fatal("state crossed model configuration", err)
			}
		})
	}
}

func TestResponsesStreamingRequestAndUsage(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "private-model-key")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer private-model-key" {
			t.Errorf("wrong provider request path or authorization: %s", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["model"] != "gpt-6.1-sol" || body["stream"] != true || body["store"] != false || body["max_output_tokens"] != float64(16384) || body["max_tokens"] != nil || body["messages"] != nil {
			t.Errorf("wrong Responses request: %#v", body)
		}
		input, _ := body["input"].([]any)
		if len(input) != 1 || input[0].(map[string]any)["content"] != "hello" {
			t.Errorf("wrong input: %#v", input)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		responseEvent(w, "response.output_text.delta", map[string]any{"delta": "hel"})
		responseEvent(w, "response.output_text.delta", map[string]any{"delta": "lo"})
		completeResponse(w, responseText)
	}))
	defer srv.Close()
	var deltas []string
	out, err := model.New(srv.Client()).Generate(t.Context(), responsesRequest(srv.URL+"/v1/"), func(d core.Delta) { deltas = append(deltas, d.Text) })
	if err != nil || out.Text != "hello" || out.FinishReason != "stop" || out.Usage != (core.Usage{InputTokens: 10, OutputTokens: 5, TotalTokens: 15}) || strings.Join(deltas, "") != "hello" {
		t.Fatalf("response: %#v, deltas=%v, err=%v", out, deltas, err)
	}
}

func TestResponsesInvalidStreamsNeverReturnExecutableCalls(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	for name, body := range map[string]string{
		"interrupted":            "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n",
		"incomplete":             "data: {\"type\":\"response.incomplete\",\"response\":{\"status\":\"incomplete\"}}\n\n",
		"failed":                 "data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"message\":\"private-error\"}}}\n\n",
		"malformed":              "data: {broken}\n\n",
		"unknown tool":           `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","call_id":"call1","name":"not_advertised","arguments":"{}"}]}}` + "\n\n",
		"bad arguments":          `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","call_id":"call1","name":"read_file","arguments":"null"}]}}` + "\n\n",
		"duplicate call":         `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","call_id":"call1","name":"read_file","arguments":"{}"},{"type":"function_call","call_id":"call1","name":"read_file","arguments":"{}"}]}}` + "\n\n",
		"wrong status":           `data: {"type":"response.completed","response":{"status":"incomplete","output":[]}}` + "\n\n",
		"unexpected hosted tool": `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"web_search_call","id":"hosted"}]}}` + "\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, body)
			}))
			defer srv.Close()
			req := responsesRequest(srv.URL)
			req.Tools = []core.ToolDefinition{{Name: "read_file", Parameters: json.RawMessage(`{"type":"object"}`)}}
			out, err := model.New(srv.Client()).Generate(t.Context(), req, nil)
			if err == nil || len(out.ToolCalls) != 0 || strings.Contains(err.Error(), "private-error") {
				t.Fatalf("unsafe response: %#v, %v", out, err)
			}
		})
	}
}

func TestResponsesProviderErrorsAndCancellation(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	for _, status := range []int{400, 401, 403, 429, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, `{"error":{"message":"private-error"}}`)
			}))
			defer srv.Close()
			_, err := model.New(srv.Client()).Generate(t.Context(), responsesRequest(srv.URL), nil)
			if err == nil || strings.Contains(err.Error(), "private-error") || core.AsError(err).Retryable != (status == 429 || status >= 500) {
				t.Fatalf("wrong error: %v", err)
			}
		})
	}
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": waiting\n\n")
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := model.New(srv.Client()).Generate(ctx, responsesRequest(srv.URL), nil); done <- err }()
	<-started
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled request succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation ignored")
	}
}

func TestResponsesStreamsDisplaySummaryOnlyDuringDebug(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	for _, debug := range []bool{true, false} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Reasoning map[string]string `json:"reasoning"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				if (body.Reasoning["summary"] == "auto") != debug || body.Reasoning["effort"] != "medium" {
					t.Errorf("unexpected reasoning options: %v", body.Reasoning)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				responseEvent(w, "response.reasoning_text.delta", map[string]any{"delta": "private"})
				responseEvent(w, "response.reasoning_summary_text.delta", map[string]any{"delta": "Check totals."})
				completeResponse(w, `[{"type":"reasoning","id":"rs1","summary":[{"type":"summary_text","text":"Check totals."}],"encrypted_content":"opaque"},{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"done"}]}]`)
			}))
			defer srv.Close()
			req := responsesRequest(srv.URL)
			req.Debug = debug
			req.Config.Parameters = map[string]json.RawMessage{"reasoning": json.RawMessage(`{"effort":"medium","summary":"auto"}`)}
			var summary string
			got, err := model.New(srv.Client()).Generate(t.Context(), req, func(delta core.Delta) {
				if delta.Type == "reasoning_summary.delta" {
					summary += delta.Text
				}
				if strings.Contains(delta.Text, "private") || strings.Contains(delta.Text, "opaque") {
					t.Fatal("internal reasoning was exposed")
				}
			})
			expected := ""
			if debug {
				expected = "Check totals."
			}
			if err != nil || got.Text != "done" || summary != expected || got.ReasoningSummary != expected {
				t.Fatalf("text=%q summary=%q committed=%q err=%v", got.Text, summary, got.ReasoningSummary, err)
			}
		})
	}
}
