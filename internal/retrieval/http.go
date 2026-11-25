// Package retrieval adapts external, read-only search services. It does not index documents.
package retrieval

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

type HTTP struct {
	client  *http.Client
	secrets core.SecretResolver
}

func NewHTTP(client *http.Client) *HTTP {
	c := http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 32, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 10 * time.Second}}
	if client != nil {
		c = *client
	}
	c.Timeout = 0
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &HTTP{client: &c}
}
func problem(code, message string, status int, retry bool) error {
	return &core.Error{Code: code, Message: message, HTTPStatus: status, Stage: "retrieval", Retryable: retry}
}
func validRequest(r core.RetrievalRequest) error {
	if r.TenantScope == "" || len(r.SourceIDs) == 0 || r.TopK < 1 || r.TopK > r.Source.TopK || strings.TrimSpace(r.Query) == "" || len(r.Query) > 8192 || len(r.Cursor) > 2048 {
		return core.Invalid("INVALID_RETRIEVAL_REQUEST", "invalid query, scope or result limit")
	}
	for _, s := range r.SourceIDs {
		if !slices.Contains(r.Source.SourceIDs, s) {
			return core.Invalid("INVALID_RETRIEVAL_REQUEST", "source is not authorized")
		}
	}
	raw, e := json.Marshal(r.Filters)
	if e != nil || len(raw) > 16384 {
		return core.Invalid("INVALID_RETRIEVAL_REQUEST", "filters exceed 16 KiB")
	}
	for _, key := range []string{"tenant_id", "tenant_scope", "source_ids", "source_id", "authorization"} {
		if _, ok := r.Filters[key]; ok {
			return core.Invalid("INVALID_RETRIEVAL_REQUEST", "identity and source filters are configured by the host")
		}
	}
	return nil
}
func (h *HTTP) Search(ctx context.Context, r core.RetrievalRequest) (core.RetrievalResult, error) {
	var result core.RetrievalResult
	if e := validRequest(r); e != nil {
		return result, e
	}
	seconds := r.Source.TimeoutSeconds
	if seconds < 1 {
		seconds = 30
	}
	call, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	payload, _ := json.Marshal(r)
	req, e := http.NewRequestWithContext(call, "POST", r.Source.Endpoint, bytes.NewReader(payload))
	if e != nil {
		return result, core.Invalid("INVALID_RETRIEVAL_ENDPOINT", "retrieval endpoint is invalid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if r.Source.APIKeyEnv != "" {
		credential, secretErr := secret.Resolve(ctx, h.secrets, r.TenantScope, "retrieval", r.Source.APIKeyEnv)
		key := credential.Value
		if secretErr != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			return result, problem("RETRIEVAL_AUTH_FAILED", "retrieval credential is unavailable", 502, false)
		}
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, e := h.client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, problem("RETRIEVAL_UNAVAILABLE", "external retrieval timed out or is unavailable", 503, true)
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return result, problem("RETRIEVAL_AUTH_FAILED", "external retrieval rejected its configured credential", 502, false)
	}
	if res.StatusCode != 200 {
		return result, problem("RETRIEVAL_UNAVAILABLE", "external retrieval returned an unsuccessful status", 502, res.StatusCode == 429 || res.StatusCode >= 500)
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if e != nil {
		return result, problem("RETRIEVAL_UNAVAILABLE", "external retrieval response was interrupted", 502, true)
	}
	if len(raw) > 2<<20 {
		return result, problem("RETRIEVAL_RESULT_TOO_LARGE", "retrieval response exceeds 2 MiB", 502, false)
	}
	if json.Unmarshal(raw, &result) != nil || result.Hits == nil || len(result.Hits) > r.TopK || len(result.NextCursor) > 2048 {
		return core.RetrievalResult{}, problem("RETRIEVAL_PROTOCOL_ERROR", "retrieval response does not match the search contract", 502, false)
	}
	for _, hit := range result.Hits {
		if !slices.Contains(r.SourceIDs, hit.SourceID) {
			return core.RetrievalResult{}, problem("RETRIEVAL_SCOPE_VIOLATION", "retrieval returned an unauthorized source", 502, false)
		}
		if hit.DocumentID == "" || len(hit.DocumentID) > 1024 || len(hit.ChunkID) > 1024 || len(hit.Title) > 2048 || len(hit.Snippet) > 16384 || len(hit.SourceVersion) > 1024 || len(hit.URL) > 4096 {
			return core.RetrievalResult{}, problem("RETRIEVAL_PROTOCOL_ERROR", "retrieval evidence fields exceed the contract", 502, false)
		}
		if hit.URL != "" {
			u, e := url.Parse(hit.URL)
			if e != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
				return core.RetrievalResult{}, problem("RETRIEVAL_PROTOCOL_ERROR", "retrieval evidence URL is invalid", 502, false)
			}
		}
	}
	return result, nil
}

func (h *HTTP) WithSecrets(resolver core.SecretResolver) *HTTP { h.secrets = resolver; return h }
