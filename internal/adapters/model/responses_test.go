package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestResponsesRejectsLegacyProtocolName(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("requested provider with unsupported protocol")
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer s.Close()
	_, err := New().Generate(context.Background(), domain.ModelRequest{
		Config: domain.ModelConfig{Protocol: "openai_responses", Endpoint: s.URL, Model: "test"},
	}, nil)
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.Code != "unsupported_protocol" {
		t.Fatalf("error = %v, want unsupported protocol", err)
	}
}

func TestSeedUsesCanonicalProviderDefault(t *testing.T) {
	endpoint, err := responseURL("", "seed")
	if err != nil || endpoint.String() != "https://ark.cn-beijing.volces.com/api/v3/responses" {
		t.Fatalf("Seed endpoint = %v, %v", endpoint, err)
	}
	if endpoint, err := responseURL("", "volcengine_ark"); err == nil {
		t.Fatalf("old provider name selected default endpoint %s", endpoint)
	}
}

func TestResponsesStreamsBeforeCompleting(t *testing.T) {
	delta := make(chan string, 1)
	observed := make(chan string, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Input  []map[string]any
			Stream bool
		}
		err := json.NewDecoder(r.Body).Decode(&request)
		if err != nil || !request.Stream || len(request.Input) != 4 || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("unexpected request %s: %+v %v", r.URL.Path, request, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		parts := request.Input[0]["content"].([]any)
		if len(parts) != 3 || parts[1].(map[string]any)["image_url"] != "data:image/png;base64,YQ==" || parts[2].(map[string]any)["file_data"] != "data:application/pdf;base64,Yg==" {
			t.Errorf("unexpected multimodal inputs: %+v", parts)
		}
		if request.Input[2]["call_id"] != "previous-call" || request.Input[3]["output"] != "tool result" {
			t.Errorf("missing tool history: %+v", request.Input)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.output_text.delta\ndata: {\"delta\":\"part\"}\n\n")
		w.(http.Flusher).Flush()
		select {
		case value := <-delta:
			observed <- value
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"part\"}]},{\"type\":\"function_call\",\"call_id\":\"next-call\",\"name\":\"next\",\"arguments\":\"{\\\"n\\\":1}\"}]}}\n\n")
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r, err := New().Generate(ctx, domain.ModelRequest{
		Config: domain.ModelConfig{Endpoint: s.URL + "/v1", Model: "test", SupportsImage: true, SupportsPDF: true}, Credential: "key",
		Messages: []domain.Message{
			{ID: "m1", Role: "user", Text: "question"},
			{Role: "assistant", Text: "checking", Tools: []domain.ToolCall{{ID: "previous-call", Name: "run", Arguments: json.RawMessage("{}")}}},
			{Role: "tool", Text: "tool result", ToolID: "previous-call"},
		},
		Parts: map[string][]domain.DataPart{"m1": {{MIME: "image/png", Data: []byte("a")}, {Name: "paper.pdf", MIME: "application/pdf", Data: []byte("b")}}},
	}, func(value string) { delta <- value })
	if err != nil {
		t.Fatal(err)
	}
	if <-observed != "part" || r.Text != "part" || len(r.Calls) != 1 || r.Calls[0].ID != "next-call" || string(r.Calls[0].Arguments) != "{\"n\":1}" {
		t.Fatalf("unexpected streamed response: %+v", r)
	}
}

func TestIncompleteStreamDiscardsDraft(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"draft\"}\n\n")
	}))
	defer s.Close()
	r, err := New().Generate(context.Background(), domain.ModelRequest{Config: domain.ModelConfig{Endpoint: s.URL, Model: "demo"}}, nil)
	var providerErr *Error
	if !errors.As(err, &providerErr) || providerErr.Code != "incomplete_stream" || r.Text != "" {
		t.Fatalf("unexpected result %+v and error %v", r, err)
	}
}

func TestDemoRecallsConversationAndSummarizes(t *testing.T) {
	history := []domain.Message{{Role: "user", Text: "我们的项目代号是 Atlas。"}, {Role: "assistant", Text: "记住了。"}, {Role: "user", Text: "项目代号是什么？"}}
	result, err := (Demo{}).Generate(context.Background(), domain.ModelRequest{Messages: history}, nil)
	if err != nil || !strings.Contains(result.Text, "Atlas") {
		t.Fatalf("unexpected demo result %+v %v", result, err)
	}
	result, err = (Demo{}).Generate(context.Background(), domain.ModelRequest{Prompt: "Summarize the conversation", Messages: history}, nil)
	if err != nil || !strings.Contains(result.Text, "Atlas") || len(result.Text) > 200 {
		t.Fatalf("unexpected demo summary %+v %v", result, err)
	}
}
