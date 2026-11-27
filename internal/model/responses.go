package model

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
)

// responsesState is private continuation data, scoped to the originating profile.
// It never relies on provider-side stored conversations.
type responsesState struct {
	ProfileID string            `json:"profile_id"`
	ModelID   string            `json:"model_id"`
	Endpoint  string            `json:"endpoint"`
	Output    []json.RawMessage `json:"output"`
}

const maxReasoningSummary = 32 << 10

func summaryPart(text string, remaining int) string {
	if len(text) <= remaining {
		return text
	}
	for remaining > 0 && !utf8.RuneStart(text[remaining]) {
		remaining--
	}
	return text[:remaining]
}

type responsesOutput struct {
	Summary []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"summary"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Role      string `json:"role"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Content   []struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Refusal string `json:"refusal"`
	} `json:"content"`
}

func responsesInput(request core.ModelRequest) ([]any, error) {
	input := make([]any, 0, len(request.Messages))
	for _, m := range request.Messages {
		if m.Role == "assistant" && len(m.ModelState) > 0 {
			var state responsesState
			if err := json.Unmarshal(m.ModelState, &state); err != nil {
				return nil, failure("MODEL_PROTOCOL_ERROR", "invalid persisted model state", false)
			}
			if state.ProfileID == request.Config.ID && state.ModelID == request.Config.ModelID && state.Endpoint == request.Config.Endpoint && len(state.Output) > 0 {
				for _, item := range state.Output {
					input = append(input, item)
				}
				continue
			}
		}
		switch m.Role {
		case "tool":
			input = append(input, map[string]any{"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content})
		case "assistant":
			if m.Content != "" {
				input = append(input, map[string]any{"role": "assistant", "content": m.Content})
			}
			for _, call := range m.ToolCalls {
				input = append(input, map[string]any{"type": "function_call", "call_id": call.ID, "name": call.Name, "arguments": call.Arguments})
			}
		case "system", "developer", "user":
			input = append(input, map[string]any{"role": m.Role, "content": m.Content})
		default:
			return nil, failure("MODEL_CONFIGURATION_INVALID", "invalid model message role", false)
		}
	}
	return input, nil
}

func (c *Client) generateResponses(parent context.Context, request core.ModelRequest, emit func(core.Delta)) (core.ModelResponse, error) {
	var empty core.ModelResponse
	credential, err := secret.Resolve(parent, c.secrets, request.TenantID, "model", request.Config.CredentialReference())
	if err != nil {
		if parent.Err() != nil {
			return empty, parent.Err()
		}
		return empty, failure("MODEL_CREDENTIAL_MISSING", "model credential reference is unset", false)
	}
	u, err := url.Parse(request.Config.Endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return empty, failure("MODEL_CONFIGURATION_INVALID", "invalid model endpoint", false)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/responses") {
		u.Path += "/responses"
	}
	input, err := responsesInput(request)
	if err != nil {
		return empty, err
	}
	body := map[string]any{"model": request.Config.ModelID, "input": input, "stream": true, "store": false, "include": []string{"reasoning.encrypted_content"}}
	if request.Config.MaxOutputTokens > 0 {
		body["max_output_tokens"] = request.Config.MaxOutputTokens
	}
	if len(request.Tools) > 0 {
		tools := make([]any, 0, len(request.Tools))
		for _, tool := range request.Tools {
			tools = append(tools, map[string]any{"type": "function", "name": tool.Name, "description": tool.Description, "parameters": tool.Parameters, "strict": false})
		}
		body["tools"] = tools
	}
	for name, value := range request.Config.Parameters {
		switch name {
		case "model", "input", "messages", "stream", "stream_options", "tools", "max_tokens", "max_completion_tokens", "max_output_tokens", "store", "previous_response_id", "conversation", "background", "include":
			return empty, failure("MODEL_CONFIGURATION_INVALID", "reserved model parameter override", false)
		}
		if name == "reasoning" && !request.Debug {
			var reasoning map[string]json.RawMessage
			if json.Unmarshal(value, &reasoning) == nil && reasoning != nil {
				delete(reasoning, "summary")
				delete(reasoning, "generate_summary")
				if len(reasoning) > 0 {
					body[name] = reasoning
				}
				continue
			}
		}
		body[name] = value
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return empty, failure("MODEL_CONFIGURATION_INVALID", "model parameters are not valid JSON", false)
	}
	seconds := request.Config.TimeoutSeconds
	if seconds <= 0 {
		seconds = 120
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(encoded))
	if err != nil {
		return empty, failure("MODEL_CONFIGURATION_INVALID", "cannot construct model request", false)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+credential.Value)
	resp, err := c.http.Do(req)
	if err != nil {
		return empty, transportError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		var envelope struct {
			Error struct {
				Code string `json:"code"`
				Type string `json:"type"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &envelope)
		if envelope.Error.Code == "context_length_exceeded" || envelope.Error.Type == "context_length_exceeded" || envelope.Error.Code == "context_window_exceeded" {
			return empty, failure("MODEL_CONTEXT_OVERFLOW", "model context window exceeded", false)
		}
		switch resp.StatusCode {
		case 401, 403:
			return empty, failure("MODEL_AUTH_FAILED", "model provider rejected its credential or permissions", false)
		case 429:
			return empty, failure("MODEL_RATE_LIMITED", "model provider rate limit reached", true)
		default:
			return empty, failure("MODEL_REQUEST_FAILED", "model provider rejected or failed the request", resp.StatusCode >= 500 || resp.StatusCode == 408)
		}
	}
	if !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return empty, failure("MODEL_PROTOCOL_ERROR", "model provider did not return an event stream", false)
	}
	reader := &io.LimitedReader{R: resp.Body, N: (8 << 20) + 1}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	var frame []string
	var streamed strings.Builder
	index := 0
	summaryIndex, summaryBytes := 0, 0
	consume := func(data string) (core.ModelResponse, bool, error) {
		var event struct {
			Type     string `json:"type"`
			Delta    string `json:"delta"`
			Code     string `json:"code"`
			Response struct {
				Status string            `json:"status"`
				Output []json.RawMessage `json:"output"`
				Usage  struct {
					Input   int64 `json:"input_tokens"`
					Output  int64 `json:"output_tokens"`
					Total   int64 `json:"total_tokens"`
					Details struct {
						Reasoning int64 `json:"reasoning_tokens"`
					} `json:"output_tokens_details"`
				} `json:"usage"`
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			} `json:"response"`
		}
		if json.Unmarshal([]byte(data), &event) != nil || event.Type == "" {
			return empty, false, failure("MODEL_PROTOCOL_ERROR", "invalid model event JSON", false)
		}
		switch event.Type {
		case "response.output_text.delta", "response.refusal.delta":
			streamed.WriteString(event.Delta)
			if emit != nil && event.Delta != "" {
				emit(core.Delta{Type: "assistant.delta", Index: index, Text: event.Delta})
				index++
			}
		case "response.reasoning_summary_text.delta":
			if request.Debug && emit != nil && summaryBytes < maxReasoningSummary {
				part := summaryPart(event.Delta, maxReasoningSummary-summaryBytes)
				if part != "" {
					emit(core.Delta{Type: "reasoning_summary.delta", Index: summaryIndex, Text: part})
					summaryBytes += len(part)
					summaryIndex++
				}
			}
		case "response.completed":
			if event.Response.Status != "completed" {
				return empty, false, failure("MODEL_PROTOCOL_ERROR", "invalid model completion status", false)
			}
			out, err := completedResponse(request, event.Response.Output)
			if err != nil {
				return empty, false, err
			}
			if request.Debug && event.Response.Usage.Details.Reasoning > 0 {
				out.ReasoningTokens = event.Response.Usage.Details.Reasoning
			}
			out.Usage = core.Usage{InputTokens: event.Response.Usage.Input, OutputTokens: event.Response.Usage.Output, TotalTokens: event.Response.Usage.Total}
			if out.Usage.InputTokens < 0 || out.Usage.OutputTokens < 0 || out.Usage.TotalTokens < 0 {
				return empty, false, failure("MODEL_PROTOCOL_ERROR", "invalid model usage", false)
			}
			if out.Usage.TotalTokens == 0 {
				out.Usage.TotalTokens = out.Usage.InputTokens + out.Usage.OutputTokens
			}
			if streamed.Len() > 0 && streamed.String() != out.Text {
				return empty, false, failure("MODEL_PROTOCOL_ERROR", "streamed text disagrees with completed output", false)
			}
			if streamed.Len() == 0 && out.Text != "" && emit != nil {
				emit(core.Delta{Type: "assistant.delta", Index: index, Text: out.Text})
			}
			return out, true, nil
		case "response.incomplete":
			return empty, false, failure("MODEL_OUTPUT_TRUNCATED", "model response did not complete normally; increase output budget if needed", false)
		case "response.failed", "error":
			code := event.Code
			if code == "" {
				code = event.Response.Error.Code
			}
			if code == "context_length_exceeded" || code == "context_window_exceeded" {
				return empty, false, failure("MODEL_CONTEXT_OVERFLOW", "model context window exceeded", false)
			}
			return empty, false, failure("MODEL_STREAM_ERROR", "model provider returned an in-stream error", false)
		}
		return empty, false, nil
	}
	for scanner.Scan() {
		if reader.N <= 0 {
			return empty, failure("MODEL_OUTPUT_TOO_LARGE", "model stream exceeds output limit", false)
		}
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			if len(frame) > 0 {
				out, done, err := consume(strings.Join(frame, "\n"))
				if err != nil {
					return empty, err
				}
				if done {
					return out, nil
				}
				frame = nil
			}
		} else if strings.HasPrefix(line, "data:") {
			frame = append(frame, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if ctx.Err() != nil {
		return empty, transportError(ctx, ctx.Err())
	}
	if reader.N <= 0 {
		return empty, failure("MODEL_OUTPUT_TOO_LARGE", "model stream exceeds output limit", false)
	}
	return empty, failure("MODEL_STREAM_INTERRUPTED", "model stream ended before a complete terminal response", true)
}

func completedResponse(request core.ModelRequest, output []json.RawMessage) (core.ModelResponse, error) {
	var out core.ModelResponse
	var text, summary strings.Builder
	seen := map[string]bool{}
	for _, raw := range output {
		var item responsesOutput
		if json.Unmarshal(raw, &item) != nil || (item.Status != "" && item.Status != "completed") {
			return core.ModelResponse{}, failure("MODEL_PROTOCOL_ERROR", "invalid completed model output", false)
		}
		switch item.Type {
		case "reasoning":
			if request.Debug {
				for _, part := range item.Summary {
					if part.Type != "summary_text" || part.Text == "" || summary.Len() >= maxReasoningSummary-2 {
						continue
					}
					if summary.Len() > 0 {
						summary.WriteString("\n\n")
					}
					summary.WriteString(summaryPart(part.Text, maxReasoningSummary-summary.Len()))
				}
			}
		case "message":
			if item.Role != "assistant" {
				return core.ModelResponse{}, failure("MODEL_PROTOCOL_ERROR", "invalid model output role", false)
			}
			for _, part := range item.Content {
				switch part.Type {
				case "output_text":
					text.WriteString(part.Text)
				case "refusal":
					text.WriteString(part.Refusal)
				default:
					return core.ModelResponse{}, failure("MODEL_PROTOCOL_ERROR", "unsupported model content type", false)
				}
			}
		case "function_call":
			var args map[string]json.RawMessage
			if item.CallID == "" || item.Name == "" || seen[item.CallID] || len(item.Arguments) > 1<<20 || json.Unmarshal([]byte(item.Arguments), &args) != nil || args == nil || len(out.ToolCalls) >= 64 {
				return core.ModelResponse{}, failure("MODEL_PROTOCOL_ERROR", "incomplete or invalid tool call", false)
			}
			known := false
			for _, def := range request.Tools {
				if def.Name == item.Name {
					known = true
					break
				}
			}
			if !known {
				return core.ModelResponse{}, failure("MODEL_UNEXPECTED_TOOL_CALL", "model requested an unadvertised tool", false)
			}
			seen[item.CallID] = true
			out.ToolCalls = append(out.ToolCalls, core.ToolCall{ID: item.CallID, Name: item.Name, Arguments: item.Arguments})
		default:
			return core.ModelResponse{}, failure("MODEL_PROTOCOL_ERROR", "unsupported model output item", false)
		}
	}
	out.Text = text.String()
	out.ReasoningSummary = summary.String()
	out.FinishReason = "stop"
	if len(out.ToolCalls) > 0 {
		out.FinishReason = "tool_calls"
	}
	if out.Text == "" && len(out.ToolCalls) == 0 {
		return core.ModelResponse{}, failure("MODEL_EMPTY_RESPONSE", "model returned no answer", false)
	}
	out.ModelState, _ = json.Marshal(responsesState{ProfileID: request.Config.ID, ModelID: request.Config.ModelID, Endpoint: request.Config.Endpoint, Output: output})
	return out, nil
}
