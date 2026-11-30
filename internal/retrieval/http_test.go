package retrieval_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/retrieval"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func source(url string) core.KnowledgeSource {
	return core.KnowledgeSource{ID: "docs", Endpoint: url, APIKeyEnv: "RETRIEVAL_TEST_KEY", SourceIDs: []string{"allowed"}, TopK: 4, TimeoutSeconds: 1}
}
func TestHTTPRetrievalScopeEvidenceAndRecovery(t *testing.T) {
	t.Setenv("RETRIEVAL_TEST_KEY", "retrieval-secret")
	var count int
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if r.Header.Get("Authorization") != "Bearer retrieval-secret" {
			t.Error("missing scoped credential")
		}
		var req core.RetrievalRequest
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		if req.TenantScope != "tenant-a" || len(req.SourceIDs) != 1 || req.SourceIDs[0] != "allowed" || req.Query != "question" || req.TopK != 2 {
			t.Errorf("untrusted scope: %+v", req)
		}
		json.NewEncoder(w).Encode(core.RetrievalResult{Hits: []core.RetrievalHit{{SourceID: "allowed", DocumentID: "doc", Title: "Guide", Snippet: "evidence", URL: "https://docs.example.com/guide", SourceVersion: "v2"}}})
	}))
	defer host.Close()
	cfg := core.AgentConfig{TenantID: "tenant-a", KnowledgeSources: []core.KnowledgeSource{source(host.URL)}}
	tools := retrieval.NewTools(retrieval.NewHTTP(nil))
	defs := tools.Definitions(cfg)
	if len(defs) != 1 {
		t.Fatal(defs)
	}
	v := core.ToolInvocation{TenantID: cfg.TenantID, ConversationID: "conv", Definition: defs[0], ToolCall: core.ToolCall{Name: defs[0].Name, Arguments: `{"query":"question","top_k":2}`}}
	if e := tools.Prepare(context.Background(), v, cfg); e != nil {
		t.Fatal(e)
	}
	for _, recovered := range []bool{false, true} {
		v.StartAuthorized = recovered
		res, e := tools.Execute(context.Background(), v, cfg)
		if e != nil || res.Error != nil || !strings.Contains(string(res.Data), "https://docs.example.com/guide") {
			t.Fatal(res, e)
		}
	}
	if count != 2 {
		t.Fatal("read-only recovery did not safely repeat", count)
	}
	v.ToolCall.Arguments = `{"query":"question","tenant_scope":"other","source_ids":["secret"]}`
	if e := tools.Prepare(context.Background(), v, cfg); e == nil {
		t.Fatal("model could override source scope")
	}
	v.ToolCall.Arguments = `{"query":"question","filters":{"tenant_id":"other"}}`
	if e := tools.Prepare(context.Background(), v, cfg); e == nil {
		t.Fatal("reserved identity filter accepted")
	}
}
func TestRetrievalEmptyMalformedFailureAndBounds(t *testing.T) {
	t.Setenv("RETRIEVAL_TEST_KEY", "secret")
	for _, tc := range []struct {
		name, body string
		status     int
		code       string
		hits       int
	}{
		{"no hits", `{"hits":[]}`, 200, "", 0},
		{"empty snippet", `{"hits":[{"source_id":"allowed","document_id":"doc","snippet":""}]}`, 200, "", 1},
		{"other source", `{"hits":[{"source_id":"private","document_id":"doc"}]}`, 200, "RETRIEVAL_SCOPE_VIOLATION", 0},
		{"malformed", `{`, 200, "RETRIEVAL_PROTOCOL_ERROR", 0},
		{"oversize", strings.Repeat("x", (2<<20)+1), 200, "RETRIEVAL_RESULT_TOO_LARGE", 0},
		{"unauthorized", `secret-in-body`, 401, "RETRIEVAL_AUTH_FAILED", 0},
		{"unavailable", `secret-in-body`, 503, "RETRIEVAL_UNAVAILABLE", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); w.Write([]byte(tc.body)) }))
			defer host.Close()
			src := source(host.URL)
			res, e := retrieval.NewHTTP(nil).Search(context.Background(), core.RetrievalRequest{Source: src, TenantScope: "a", SourceIDs: src.SourceIDs, Query: "q", TopK: 2})
			if tc.code == "" {
				if e != nil || len(res.Hits) != tc.hits {
					t.Fatal(res, e)
				}
			} else if core.AsError(e).Code != tc.code || strings.Contains(core.AsError(e).Message, "secret-in-body") {
				t.Fatal(e)
			}
		})
	}
}

func TestRetrievalTimeoutAndRedirectDoNotExposeCredentials(t *testing.T) {
	t.Setenv("RETRIEVAL_TEST_KEY", "secret")
	var redirected int
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected++; w.Write([]byte(`{"hits":[]}`)) }))
	defer target.Close()
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer host.Close()
	src := source(host.URL)
	req := core.RetrievalRequest{Source: src, TenantScope: "a", SourceIDs: src.SourceIDs, Query: "q", TopK: 2}
	if _, e := retrieval.NewHTTP(nil).Search(context.Background(), req); e == nil || redirected != 0 {
		t.Fatal("redirect followed with scoped credentials", e, redirected)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := retrieval.NewHTTP(nil).Search(canceled, req); e != context.Canceled {
		t.Fatal("cancellation ignored", e)
	}
}

func TestRetrievalDeadlineIsBounded(t *testing.T) {
	t.Setenv("RETRIEVAL_TEST_KEY", "secret")
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer host.Close()
	src := source(host.URL)
	start := time.Now()
	_, e := retrieval.NewHTTP(nil).Search(context.Background(), core.RetrievalRequest{Source: src, TenantScope: "a", SourceIDs: src.SourceIDs, Query: "q", TopK: 2})
	if core.AsError(e).Code != "RETRIEVAL_UNAVAILABLE" || time.Since(start) > 2500*time.Millisecond {
		t.Fatal("search exceeded timeout", e)
	}
}
