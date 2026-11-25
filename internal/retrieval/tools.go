package retrieval

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"strings"
)

type Tools struct{ provider core.RetrievalProvider }

func NewTools(p core.RetrievalProvider) *Tools { return &Tools{p} }
func definition(s core.KnowledgeSource) core.ToolDefinition {
	raw, _ := json.Marshal(s)
	sum := sha256.Sum256(raw)
	name := sha256.Sum256([]byte(s.ID))
	schema, _ := json.Marshal(map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string", "minLength": 1, "maxLength": 8192}, "top_k": map[string]any{"type": "integer", "minimum": 1, "maximum": s.TopK}, "filters": map[string]any{"type": "object"}, "cursor": map[string]any{"type": "string", "maxLength": 2048}}, "required": []string{"query"}, "additionalProperties": false})
	return core.ToolDefinition{Name: "retrieve_" + hex.EncodeToString(name[:20]), Description: "Read-only search of configured knowledge source " + s.ID + ". Preserve document IDs and source URLs when answering; no hits means insufficient evidence, not a fabricated answer.", Parameters: schema, Route: &core.ToolRoute{Adapter: "retrieval", ServerID: s.ID, Kind: "search", Name: s.ID, Version: hex.EncodeToString(sum[:])}}
}
func (*Tools) Definitions(cfg core.AgentConfig) []core.ToolDefinition {
	out := []core.ToolDefinition{}
	for _, s := range cfg.KnowledgeSources {
		out = append(out, definition(s))
	}
	return out
}
func request(v core.ToolInvocation, cfg core.AgentConfig) (core.RetrievalRequest, error) {
	var r core.RetrievalRequest
	if v.TenantID != cfg.TenantID {
		return r, core.NotFound()
	}
	var args struct {
		Query   string         `json:"query"`
		TopK    int            `json:"top_k"`
		Filters map[string]any `json:"filters"`
		Cursor  string         `json:"cursor"`
	}
	decoder := json.NewDecoder(strings.NewReader(v.ToolCall.Arguments))
	decoder.DisallowUnknownFields()
	if len(v.ToolCall.Arguments) > 32768 || decoder.Decode(&args) != nil || decoder.Decode(new(any)) != io.EOF {
		return r, core.Invalid("INVALID_RETRIEVAL_REQUEST", "invalid search arguments")
	}
	for _, s := range cfg.KnowledgeSources {
		d := definition(s)
		if d.Name == v.ToolCall.Name {
			r = core.RetrievalRequest{Source: s, TenantScope: cfg.TenantID, SourceIDs: append([]string{}, s.SourceIDs...), Query: args.Query, TopK: args.TopK, Filters: args.Filters, Cursor: args.Cursor}
			if r.TopK == 0 {
				r.TopK = s.TopK
			}
			return r, validRequest(r)
		}
	}
	return r, core.NotFound()
}
func (*Tools) Prepare(_ context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	_, e := request(v, cfg)
	return e
}
func (t *Tools) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	r, e := request(v, cfg)
	if e != nil {
		return core.ToolResult{ExitCode: 1, Error: core.AsError(e)}, nil
	}
	result, e := t.provider.Search(ctx, r)
	if e != nil {
		if ctx.Err() != nil {
			return core.ToolResult{Canceled: true, ExitCode: 130}, nil
		}
		return core.ToolResult{ExitCode: 1, Error: core.AsError(e)}, nil
	}
	status := "matched"
	if len(result.Hits) == 0 {
		status = "no_hits"
	}
	raw, _ := json.Marshal(map[string]any{"knowledge_source_id": r.Source.ID, "status": status, "evidence": result})
	refs := []core.SourceReference{}
	for _, hit := range result.Hits {
		refs = append(refs, core.SourceReference{SourceID: hit.SourceID, DocumentID: hit.DocumentID, Title: hit.Title, URL: hit.URL})
	}
	return core.ToolResult{Data: raw, Sources: refs, TotalBytes: int64(len(raw))}, nil
}
func (*Tools) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Canceled: true, ExitCode: 130}, nil
}
