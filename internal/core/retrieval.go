package core

import "context"

// RetrievalProvider performs read-only searches. Implementations must not mutate
// business data; this contract permits recovery to repeat an uncommitted search.
type RetrievalProvider interface {
	Search(context.Context, RetrievalRequest) (RetrievalResult, error)
}
type RetrievalRequest struct {
	Source      KnowledgeSource `json:"-"`
	TenantScope string          `json:"tenant_scope"`
	SourceIDs   []string        `json:"source_ids"`
	Query       string          `json:"query"`
	TopK        int             `json:"top_k"`
	Filters     map[string]any  `json:"filters,omitempty"`
	Cursor      string          `json:"cursor,omitempty"`
}
type RetrievalHit struct {
	SourceID      string   `json:"source_id"`
	DocumentID    string   `json:"document_id"`
	ChunkID       string   `json:"chunk_id,omitempty"`
	Title         string   `json:"title"`
	Snippet       string   `json:"snippet"`
	URL           string   `json:"url,omitempty"`
	Score         *float64 `json:"score,omitempty"`
	SourceVersion string   `json:"source_version,omitempty"`
}
type RetrievalResult struct {
	Hits       []RetrievalHit `json:"hits"`
	NextCursor string         `json:"next_cursor,omitempty"`
}
