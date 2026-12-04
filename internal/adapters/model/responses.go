package model

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

// Error describes a failed provider request or an unsuccessful stream terminal event.
type Error struct {
	Status                   int
	Code, Message, RequestID string
}

func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("model: %s: %s", e.Code, e.Message)
	}
	return "model: " + e.Code
}

func (e *Error) Retryable() bool {
	return e.Status == http.StatusTooManyRequests || e.Status >= 500 ||
		e.Code == "transport_error" || e.Code == "incomplete_stream" || e.Code == "server_error" ||
		e.Code == "rate_limit_exceeded"
}

type Client struct{ http *http.Client }

var _ domain.Model = (*Client)(nil)

func New() *Client {
	return &Client{http: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type requestPayload struct {
	Model        string            `json:"model"`
	Instructions string            `json:"instructions,omitempty"`
	Input        []map[string]any  `json:"input,omitempty"`
	Tools        []map[string]any  `json:"tools,omitempty"`
	MaxOutput    int               `json:"max_output_tokens,omitempty"`
	Store        bool              `json:"store"`
	Stream       bool              `json:"stream"`
	Reasoning    map[string]string `json:"reasoning,omitempty"`
}

func (c *Client) Generate(ctx context.Context, r domain.ModelRequest, delta func(string)) (domain.ModelResponse, error) {
	provider := strings.ToLower(strings.TrimSpace(r.Config.Provider))
	endpoint, err := responseURL(r.Config.Endpoint, provider)
	if err != nil {
		return domain.ModelResponse{}, err
	}
	if strings.TrimSpace(r.Config.Model) == "" {
		return domain.ModelResponse{}, &Error{Code: "missing_model"}
	}
	switch r.Config.Protocol {
	case "", "responses", "openai_responses":
	default:
		return domain.ModelResponse{}, &Error{Code: "unsupported_protocol"}
	}

	fileIDs := map[string]string{}
	if provider == "deepseek" {
		defer c.deleteFiles(endpoint, r.Credential, fileIDs)
	}
	req := requestPayload{Model: r.Config.Model, Instructions: r.Prompt, MaxOutput: r.MaxOutput, Stream: true}
	if provider == "deepseek" {
		// The local transcript stores visible messages and function calls, which
		// do not contain the provider's reasoning required to resume thinking mode.
		req.Reasoning = map[string]string{"effort": "none"}
	}
	for _, msg := range r.Messages {
		if msg.Role == "tool" {
			req.Input = append(req.Input, map[string]any{"type": "function_call_output", "call_id": msg.ToolID, "output": msg.Text})
			continue
		}
		partType := "input_text"
		if msg.Role == "assistant" {
			partType = "output_text"
		}
		content := []map[string]any{}
		if msg.Text != "" {
			content = append(content, map[string]any{"type": partType, "text": msg.Text})
		}
		for _, file := range r.Parts[msg.ID] {
			part, err := c.inputPart(ctx, endpoint, provider, r, file, fileIDs)
			if err != nil {
				return domain.ModelResponse{}, err
			}
			content = append(content, part)
		}
		if len(content) > 0 {
			req.Input = append(req.Input, map[string]any{"type": "message", "role": msg.Role, "content": content})
		}
		for _, call := range msg.Tools {
			args := string(call.Arguments)
			if args == "" {
				args = "{}"
			}
			req.Input = append(req.Input, map[string]any{"type": "function_call", "call_id": call.ID, "name": call.Name, "arguments": args})
		}
	}
	for _, tool := range r.Tools {
		schema := tool.Schema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		req.Tools = append(req.Tools, map[string]any{"type": "function", "name": tool.Name, "description": tool.Description, "parameters": schema, "strict": false})
	}
	data, err := json.Marshal(req)
	if err != nil {
		return domain.ModelResponse{}, fmt.Errorf("build model request: %w", err)
	}
	response, err := c.send(ctx, http.MethodPost, endpoint.String(), "application/json", "text/event-stream", r.Credential, bytes.NewReader(data))
	if err != nil {
		return domain.ModelResponse{}, err
	}
	defer response.Body.Close()
	requestID := response.Header.Get("X-Request-ID")
	if contentType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type")); contentType == "application/json" {
		var payload resultPayload
		if err := json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(&payload); err != nil {
			return domain.ModelResponse{}, &Error{Code: "invalid_response", RequestID: requestID}
		}
		if payload.Status != "completed" {
			return domain.ModelResponse{}, terminalError(payload, requestID, r.Credential)
		}
		answer, err := convertOutput(payload.Output, nil, "")
		if err == nil && delta != nil && answer.Text != "" {
			delta(answer.Text)
		}
		return answer, err
	}
	return readStream(response.Body, requestID, r.Credential, delta)
}

func responseURL(endpoint, provider string) (*url.URL, error) {
	if endpoint == "" {
		switch provider {
		case "", "openai":
			endpoint = "https://api.openai.com/v1"
		case "deepseek":
			endpoint = "https://api.deepseek.com"
		case "ark", "volcengine", "seed", "volcengine_ark":
			endpoint = "https://ark.cn-beijing.volces.com/api/v3"
		}
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, &Error{Code: "invalid_endpoint"}
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if path.Base(u.Path) != "responses" {
		u.Path += "/responses"
	}
	return u, nil
}

func (c *Client) send(ctx context.Context, method, endpoint, contentType, accept, credential string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, &Error{Code: "invalid_request"}
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", accept)
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	response, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Code: "transport_error", Message: "provider connection failed"}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		defer response.Body.Close()
		var payload providerProblem
		_ = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&payload)
		failure := errorFrom(payload.Error, "http_error", response.Header.Get("X-Request-ID"), credential)
		failure.Status = response.StatusCode
		if failure.Message == "" {
			failure.Message = http.StatusText(response.StatusCode)
		}
		return nil, failure
	}
	return response, nil
}

func (c *Client) inputPart(ctx context.Context, endpoint *url.URL, provider string, req domain.ModelRequest, file domain.DataPart, ids map[string]string) (map[string]any, error) {
	media, _, _ := mime.ParseMediaType(file.MIME)
	switch {
	case strings.HasPrefix(media, "image/") && req.Config.SupportsImage:
		return map[string]any{"type": "input_image", "image_url": "data:" + media + ";base64," + base64.StdEncoding.EncodeToString(file.Data)}, nil
	case media == "application/pdf" && req.Config.SupportsPDF:
		name := file.Name
		if name == "" {
			name = "document.pdf"
		}
		if provider == "deepseek" {
			key := string(file.Data)
			id := ids[key]
			if id == "" {
				var err error
				id, err = c.uploadPDF(ctx, endpoint, req.Credential, name, file.Data)
				if err != nil {
					return nil, err
				}
				ids[key] = id
			}
			return map[string]any{"type": "input_file", "file_id": id}, nil
		}
		return map[string]any{"type": "input_file", "filename": name, "file_data": "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(file.Data)}, nil
	default:
		return nil, &Error{Code: "unsupported_attachment", Message: "model does not support " + file.MIME}
	}
}

func filesURL(endpoint *url.URL) string {
	u := *endpoint
	u.Path = strings.TrimSuffix(u.Path, "/responses") + "/files"
	return u.String()
}

func (c *Client) uploadPDF(ctx context.Context, endpoint *url.URL, token, name string, data []byte) (string, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("purpose", "text_recognition")
	file, err := form.CreateFormFile("file", path.Base(name))
	if err != nil {
		return "", err
	}
	if _, err = file.Write(data); err != nil {
		return "", err
	}
	if err = form.Close(); err != nil {
		return "", err
	}
	response, err := c.send(ctx, http.MethodPost, filesURL(endpoint), form.FormDataContentType(), "application/json", token, &body)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	var result struct {
		ID string `json:"id"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil || result.ID == "" {
		return "", &Error{Code: "invalid_file_upload_response"}
	}
	return result.ID, nil
}

func (c *Client) deleteFiles(endpoint *url.URL, credential string, ids map[string]string) {
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, id := range ids {
		urlWithID := *endpoint
		urlWithID.Path = strings.TrimSuffix(urlWithID.Path, "/responses") + "/files/" + id
		if response, err := c.send(ctx, http.MethodDelete, urlWithID.String(), "application/json", "application/json", credential, nil); err == nil {
			response.Body.Close()
		}
	}
}

type problem struct{ Code, Type, Message string }

type providerProblem struct{ Error problem }

type outputPart struct{ Type, Text, Refusal string }

type outputItem struct {
	Type, Name string
	CallID     string `json:"call_id"`
	Arguments  json.RawMessage
	Content    []outputPart
}

type resultPayload struct {
	Status     string
	Output     []outputItem
	Error      problem
	Incomplete struct{ Reason string } `json:"incomplete_details"`
}

func errorFrom(p problem, fallback, requestID, credential string) *Error {
	code := p.Code
	if code == "" {
		code = p.Type
	}
	if code == "" {
		code = fallback
	}
	message := p.Message
	if credential != "" {
		message = strings.ReplaceAll(message, credential, "[redacted]")
		code = strings.ReplaceAll(code, credential, "[redacted]")
	}
	if len(message) > 4096 {
		message = message[:4096]
	}
	return &Error{Code: code, Message: message, RequestID: requestID}
}

func terminalError(r resultPayload, id, credential string) error {
	if r.Incomplete.Reason != "" {
		return errorFrom(problem{Code: r.Incomplete.Reason}, "incomplete_response", id, credential)
	}
	code := "failed_response"
	if r.Status == "incomplete" {
		code = "incomplete_response"
	}
	return errorFrom(r.Error, code, id, credential)
}

type event struct {
	Type, Delta, Code, Message string
	Error                      problem
	Response                   resultPayload
	Index                      int `json:"output_index"`
	Item                       outputItem
}

func readStream(r io.Reader, requestID, credential string, emit func(string)) (domain.ModelResponse, error) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64<<10), 16<<20)
	var streamed, data strings.Builder
	var eventName string
	items := make(map[int]outputItem)

	for {
		ok := s.Scan()
		line := s.Text()
		if ok && line != "" {
			field, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "data":
				if data.Len() > 0 {
					data.WriteByte('\n')
				}
				data.WriteString(value)
				if data.Len() > 16<<20 {
					return domain.ModelResponse{}, &Error{Code: "response_event_too_large", RequestID: requestID}
				}
			case "event":
				eventName = value
			}
			continue
		}
		payload := data.String()
		data.Reset()
		name := eventName
		eventName = ""
		if payload != "" && payload != "[DONE]" {
			var e event
			if err := json.Unmarshal([]byte(payload), &e); err != nil {
				return domain.ModelResponse{}, &Error{Code: "invalid_stream_event", RequestID: requestID}
			}
			if e.Type != "" {
				name = e.Type
			}
			switch name {
			case "response.output_text.delta", "response.refusal.delta":
				streamed.WriteString(e.Delta)
				if emit != nil && e.Delta != "" {
					emit(e.Delta)
				}
			case "response.output_item.done":
				items[e.Index] = e.Item
			case "response.completed":
				if e.Response.Status != "" && e.Response.Status != "completed" {
					return domain.ModelResponse{}, terminalError(e.Response, requestID, credential)
				}
				answer, err := convertOutput(e.Response.Output, items, streamed.String())
				if err == nil && emit != nil && streamed.Len() == 0 && answer.Text != "" {
					emit(answer.Text)
				}
				return answer, err
			case "response.incomplete", "response.failed":
				if e.Response.Status == "" {
					e.Response.Status = strings.TrimPrefix(name, "response.")
				}
				return domain.ModelResponse{}, terminalError(e.Response, requestID, credential)
			case "error":
				if e.Error == (problem{}) {
					e.Error = problem{Code: e.Code, Message: e.Message}
				}
				return domain.ModelResponse{}, errorFrom(e.Error, "stream_error", requestID, credential)
			}
		}
		if !ok {
			break
		}
	}
	return domain.ModelResponse{}, &Error{Code: "incomplete_stream", RequestID: requestID}
}

func convertOutput(items []outputItem, finished map[int]outputItem, draft string) (domain.ModelResponse, error) {
	if len(items) == 0 && len(finished) != 0 {
		indexes := make([]int, 0, len(finished))
		for index := range finished {
			indexes = append(indexes, index)
		}
		sort.Ints(indexes)
		for _, index := range indexes {
			items = append(items, finished[index])
		}
	}
	var result domain.ModelResponse
	var text strings.Builder
	seen := map[string]bool{}
	for _, item := range items {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				switch part.Type {
				case "output_text":
					text.WriteString(part.Text)
				case "refusal":
					text.WriteString(part.Refusal)
				}
			}
		case "function_call":
			if item.CallID == "" || item.Name == "" || seen[item.CallID] {
				return domain.ModelResponse{}, &Error{Code: "invalid_function_call"}
			}
			seen[item.CallID] = true
			args := item.Arguments
			if len(args) > 0 && args[0] == '"' {
				var decoded string
				if json.Unmarshal(args, &decoded) != nil {
					return domain.ModelResponse{}, &Error{Code: "invalid_function_arguments"}
				}
				args = json.RawMessage(decoded)
			}
			if !json.Valid(args) {
				return domain.ModelResponse{}, &Error{Code: "invalid_function_arguments"}
			}
			result.Calls = append(result.Calls, domain.ToolCall{ID: item.CallID, Name: item.Name, Arguments: args})
		}
	}
	result.Text = text.String()
	if result.Text == "" {
		result.Text = draft
	}
	return result, nil
}
