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

func request(endpoint string) core.ModelRequest {
	return core.ModelRequest{Config: core.ModelConfig{Endpoint: endpoint, APIKeyEnv: "MODEL_TEST_KEY", ModelID: "fixture-model", TimeoutSeconds: 5, MaxOutputTokens: 64}, Messages: []core.ModelMessage{{Role: "user", Content: "hello"}}}
}
func TestStreamingAdapterAssemblesCompleteResponse(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "private-model-key")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer private-model-key" {
			t.Errorf("wrong provider request path or authorization")
		}
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if body["model"] != "fixture-model" || body["stream"] != true {
			t.Errorf("wrong model request: %#v", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"private reasoning\",\"content\":\"hel\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"lo\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3,\"total_tokens\":10}}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	var deltas []string
	out, e := model.New(srv.Client()).Generate(context.Background(), request(srv.URL+"/v1"), func(d core.Delta) { deltas = append(deltas, d.Text) })
	if e != nil || out.Text != "hello" || out.Reasoning != "private reasoning" || out.Usage.TotalTokens != 10 || strings.Join(deltas, "") != "hello" {
		t.Fatalf("response: %#v %v %v", out, deltas, e)
	}
}
func TestToolFragmentsAreValidatedAfterStreamEnds(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{\"path\":"}}]},"finish_reason":null}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"a.txt\"}"}}]},"finish_reason":"tool_calls"}]}

data: [DONE]

`)
	}))
	defer srv.Close()
	req := request(srv.URL)
	req.Tools = []core.ToolDefinition{{Name: "read_file", Parameters: json.RawMessage(`{"type":"object"}`)}}
	out, e := model.New(srv.Client()).Generate(context.Background(), req, nil)
	if e != nil || len(out.ToolCalls) != 1 || out.ToolCalls[0].Arguments != `{"path":"a.txt"}` {
		t.Fatalf("tools: %#v %v", out, e)
	}
}
func TestInvalidAndTruncatedStreamsAreNotCommitted(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	for name, body := range map[string]string{
		"no terminal":        "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"},\"finish_reason\":null}]}\n\n",
		"missing done":       "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"answer\"},\"finish_reason\":\"stop\"}]}\n\n",
		"malformed JSON":     "data: {invalid}\n\ndata: [DONE]\n\n",
		"done before finish": "data: [DONE]\n\n",
		"output length":      "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"partial\"},\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n",
		"oversized frame":    "data: " + strings.Repeat("x", (1<<20)+1) + "\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, body)
			}))
			defer srv.Close()
			if _, e := model.New(srv.Client()).Generate(context.Background(), request(srv.URL), nil); e == nil {
				t.Fatal("invalid stream accepted")
			}
		})
	}
}
func TestProviderErrorsAreClassifiedWithoutEchoingSecrets(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "secret-do-not-echo")
	for status, wantRetry := range map[int]bool{401: false, 403: false, 429: true, 500: true} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, `{"error":{"message":"secret-do-not-echo"}}`)
			}))
			defer srv.Close()
			_, e := model.New(srv.Client()).Generate(context.Background(), request(srv.URL), nil)
			if e == nil || core.AsError(e).Retryable != wantRetry || strings.Contains(e.Error(), "secret-do-not-echo") {
				t.Fatalf("unsafe or wrong error: %v", e)
			}
		})
	}
}
func TestProviderCancellationStopsHTTPRead(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "key")
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": waiting\n\n")
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := model.New(srv.Client()).Generate(ctx, request(srv.URL), nil); done <- e }()
	<-started
	cancel()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("canceled request succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("provider ignored cancellation")
	}
}

func TestProviderClassifiesContextOverflowWithoutEchoingBody(t *testing.T) {
	t.Setenv("MODEL_TEST_KEY", "private-key")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		fmt.Fprint(w, `{"error":{"code":"context_length_exceeded","message":"private prompt content"}}`)
	}))
	defer srv.Close()
	_, e := model.New(srv.Client()).Generate(context.Background(), request(srv.URL), nil)
	if core.AsError(e).Code != "MODEL_CONTEXT_OVERFLOW" || strings.Contains(e.Error(), "private prompt") {
		t.Fatal(e)
	}
}
