// Package model adapts chat-completions and OpenAI Responses streaming protocols.
package model

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
)

type Client struct {
	http    *http.Client
	secrets core.SecretResolver
}

func New(client *http.Client) *Client {
	if client == nil {
		client = &http.Client{}
	}
	return &Client{http: client}
}
func failure(code, message string, retry bool) *core.Error {
	return &core.Error{Code: code, Message: message, HTTPStatus: 502, Stage: "model", Retryable: retry}
}

type wireCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}
type wireMessage struct {
	Role       string     `json:"role"`
	Content    any        `json:"content"`
	Reasoning  string     `json:"reasoning_content,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []wireCall `json:"tool_calls,omitempty"`
}
type chunk struct {
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Content   string `json:"content"`
			Reasoning string `json:"reasoning_content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		Prompt     int64 `json:"prompt_tokens"`
		Completion int64 `json:"completion_tokens"`
		Total      int64 `json:"total_tokens"`
	} `json:"usage"`
	Error json.RawMessage `json:"error"`
}

func (c *Client) Generate(parent context.Context, request core.ModelRequest, emit func(core.Delta)) (core.ModelResponse, error) {
	if request.Config.Protocol == "openai_responses" {
		return c.generateResponses(parent, request, emit)
	}
	if request.Config.Protocol != "" && request.Config.Protocol != "openai_chat" {
		return core.ModelResponse{}, failure("MODEL_CONFIGURATION_INVALID", "unsupported model protocol", false)
	}
	var out core.ModelResponse
	credential, secretErr := secret.Resolve(parent, c.secrets, request.TenantID, "model", request.Config.CredentialReference())
	key := credential.Value
	if secretErr != nil {
		if parent.Err() != nil {
			return out, parent.Err()
		}
		return out, failure("MODEL_CREDENTIAL_MISSING", "model credential reference is unset", false)
	}
	u, err := url.Parse(request.Config.Endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return out, failure("MODEL_CONFIGURATION_INVALID", "invalid model endpoint", false)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/chat/completions") {
		u.Path += "/chat/completions"
	}
	seconds := request.Config.TimeoutSeconds
	if seconds <= 0 {
		seconds = 120
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	messages := make([]wireMessage, 0, len(request.Messages))
	for _, m := range request.Messages {
		v := wireMessage{Role: m.Role, Content: m.Content, Reasoning: m.ReasoningContent, ToolCallID: m.ToolCallID}
		for _, call := range m.ToolCalls {
			w := wireCall{ID: call.ID, Type: "function"}
			w.Function.Name = call.Name
			w.Function.Arguments = call.Arguments
			v.ToolCalls = append(v.ToolCalls, w)
		}
		if len(v.ToolCalls) > 0 && m.Content == "" {
			v.Content = nil
		}
		messages = append(messages, v)
	}
	body := map[string]any{"model": request.Config.ModelID, "messages": messages, "stream": true, "stream_options": map[string]bool{"include_usage": true}}
	if request.Config.MaxOutputTokens > 0 {
		body["max_tokens"] = request.Config.MaxOutputTokens
	}
	if len(request.Tools) > 0 {
		tools := []any{}
		for _, tool := range request.Tools {
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters}})
		}
		body["tools"] = tools
	}
	for name, value := range request.Config.Parameters {
		if _, reserved := body[name]; reserved || name == "tools" || name == "max_tokens" {
			return out, failure("MODEL_CONFIGURATION_INVALID", "reserved model parameter override", false)
		}
		body[name] = value
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return out, failure("MODEL_CONFIGURATION_INVALID", "model parameters are not valid JSON", false)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(encoded))
	if err != nil {
		return out, failure("MODEL_CONFIGURATION_INVALID", "cannot construct model request", false)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := c.http.Do(req)
	if err != nil {
		return out, transportError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errorBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if resp.StatusCode == 400 || resp.StatusCode == 413 {
			var envelope struct {
				Error struct {
					Code string `json:"code"`
					Type string `json:"type"`
				}
			}
			if json.Unmarshal(errorBody, &envelope) == nil && (envelope.Error.Code == "context_length_exceeded" || envelope.Error.Type == "context_length_exceeded" || envelope.Error.Code == "context_window_exceeded") {
				return out, failure("MODEL_CONTEXT_OVERFLOW", "model context window exceeded", false)
			}
		}
		switch resp.StatusCode {
		case 401, 403:
			return out, failure("MODEL_AUTH_FAILED", "model provider rejected its credential or permissions", false)
		case 429:
			return out, failure("MODEL_RATE_LIMITED", "model provider rate limit reached", true)
		default:
			return out, failure("MODEL_REQUEST_FAILED", "model provider rejected or failed the request", resp.StatusCode >= 500 || resp.StatusCode == 408)
		}
	}
	if !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return out, failure("MODEL_PROTOCOL_ERROR", "model provider did not return an event stream", false)
	}
	reader := &io.LimitedReader{R: resp.Body, N: (8 << 20) + 1}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var text, reason strings.Builder
	calls := map[int]*core.ToolCall{}
	done := false
	deltaIndex := 0
	frame := []string{}
	consume := func(data string) error {
		if data == "[DONE]" {
			done = true
			return nil
		}
		var part chunk
		if err := json.Unmarshal([]byte(data), &part); err != nil {
			return failure("MODEL_PROTOCOL_ERROR", "invalid model event JSON", false)
		}
		if len(part.Error) > 0 && string(part.Error) != "null" {
			return failure("MODEL_STREAM_ERROR", "model provider returned an in-stream error", false)
		}
		if part.Usage != nil {
			if part.Usage.Prompt < 0 || part.Usage.Completion < 0 || part.Usage.Total < 0 {
				return failure("MODEL_PROTOCOL_ERROR", "invalid model usage", false)
			}
			out.Usage = core.Usage{InputTokens: part.Usage.Prompt, OutputTokens: part.Usage.Completion, TotalTokens: part.Usage.Total}
		}
		for _, choice := range part.Choices {
			if choice.Index != 0 {
				continue
			}
			if choice.Delta.Content != "" {
				text.WriteString(choice.Delta.Content)
				if emit != nil {
					emit(core.Delta{Type: "assistant.delta", Index: deltaIndex, Text: choice.Delta.Content})
					deltaIndex++
				}
			}
			reason.WriteString(choice.Delta.Reasoning)
			for _, fragment := range choice.Delta.ToolCalls {
				if fragment.Index < 0 || fragment.Index >= 64 || fragment.Type != "" && fragment.Type != "function" {
					return failure("MODEL_PROTOCOL_ERROR", "unsupported tool call fragment", false)
				}
				call := calls[fragment.Index]
				if call == nil {
					call = &core.ToolCall{}
					calls[fragment.Index] = call
				}
				if fragment.ID != "" {
					if call.ID != "" && call.ID != fragment.ID {
						return failure("MODEL_PROTOCOL_ERROR", "conflicting tool call identity", false)
					}
					call.ID = fragment.ID
				}
				call.Name += fragment.Function.Name
				call.Arguments += fragment.Function.Arguments
				if len(call.Arguments) > 1<<20 {
					return failure("MODEL_OUTPUT_TOO_LARGE", "tool arguments exceed model output limit", false)
				}
			}
			if choice.FinishReason != nil {
				if out.FinishReason != "" && out.FinishReason != *choice.FinishReason {
					return failure("MODEL_PROTOCOL_ERROR", "conflicting model terminal frames", false)
				}
				out.FinishReason = *choice.FinishReason
			}
		}
		return nil
	}
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			if len(frame) > 0 {
				if err = consume(strings.Join(frame, "\n")); err != nil {
					return core.ModelResponse{}, err
				}
				frame = frame[:0]
				if done {
					break
				}
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			frame = append(frame, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if reader.N <= 0 {
		return core.ModelResponse{}, failure("MODEL_OUTPUT_TOO_LARGE", "model stream exceeds output limit", false)
	}
	if err = scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return core.ModelResponse{}, transportError(ctx, err)
		}
		return core.ModelResponse{}, failure("MODEL_STREAM_INTERRUPTED", "model event stream was interrupted or exceeded frame limits", true)
	}
	if !done || out.FinishReason == "" {
		return core.ModelResponse{}, failure("MODEL_STREAM_INTERRUPTED", "model stream ended before a complete terminal response", true)
	}
	if out.FinishReason != "stop" && out.FinishReason != "tool_calls" {
		return core.ModelResponse{}, failure("MODEL_OUTPUT_TRUNCATED", "model response did not complete normally", false)
	}
	out.Text = text.String()
	out.Reasoning = reason.String()
	indexes := make([]int, 0, len(calls))
	for index := range calls {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	seen := map[string]bool{}
	for _, index := range indexes {
		call := calls[index]
		var args map[string]any
		if call.ID == "" || call.Name == "" || seen[call.ID] || json.Unmarshal([]byte(call.Arguments), &args) != nil || args == nil {
			return core.ModelResponse{}, failure("MODEL_PROTOCOL_ERROR", "incomplete or invalid tool call", false)
		}
		known := false
		for _, def := range request.Tools {
			if def.Name == call.Name {
				known = true
			}
		}
		if !known {
			return core.ModelResponse{}, failure("MODEL_UNEXPECTED_TOOL_CALL", "model requested an unadvertised tool", false)
		}
		seen[call.ID] = true
		out.ToolCalls = append(out.ToolCalls, *call)
	}
	if out.FinishReason == "tool_calls" && len(out.ToolCalls) == 0 || out.FinishReason == "stop" && len(out.ToolCalls) > 0 {
		return core.ModelResponse{}, failure("MODEL_PROTOCOL_ERROR", "tool calls and terminal reason disagree", false)
	}
	if out.Text == "" && len(out.ToolCalls) == 0 {
		return core.ModelResponse{}, failure("MODEL_EMPTY_RESPONSE", "model returned no answer", false)
	}
	if out.Usage.TotalTokens == 0 {
		out.Usage.TotalTokens = out.Usage.InputTokens + out.Usage.OutputTokens
	}
	return out, nil
}
func transportError(ctx context.Context, err error) *core.Error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return failure("MODEL_CANCELED", "model request canceled", false)
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return failure("MODEL_TIMEOUT", "model request timed out", true)
	}
	return failure("MODEL_CONNECTION_FAILED", "model connection failed", true)
}

func (c *Client) WithSecrets(resolver core.SecretResolver) *Client { c.secrets = resolver; return c }
