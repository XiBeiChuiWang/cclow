package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gitlab.yosein.com/shawn/agent-core/internal/adapters/localexec"
	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

const (
	sessionIdle    = 5 * time.Minute
	connectTimeout = 15 * time.Second
	maxTools       = 2048
	maxResultText  = 64 << 10
)

type Executor struct {
	root     string
	journal  *localexec.Journal
	mu       sync.Mutex
	sessions map[string]*session
	closed   bool
}

type session struct {
	client *sdk.ClientSession
	idle   *time.Timer
	active int
}

var _ domain.Executor = (*Executor)(nil)

func New(root string) *Executor {
	absoluteRoot, _ := filepath.Abs(root)
	return &Executor{root: absoluteRoot, journal: localexec.NewJournal(filepath.Join(absoluteRoot, "mcp-executions")), sessions: map[string]*session{}}
}

func (e *Executor) Discover(ctx context.Context, tenant string, cfg domain.MCPConfig, credential string, env map[string]string) ([]domain.ToolDefinition, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	identity := sha256.Sum256([]byte(tenant))
	dir := filepath.Join(e.root, "mcp-discovery", hex.EncodeToString(identity[:]))
	client, err := connect(ctx, cfg, credential, env, dir)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	var tools []domain.ToolDefinition
	seen := map[string]bool{}
	cursors := map[string]bool{}
	cursor := ""
	for {
		page, err := client.ListTools(ctx, &sdk.ListToolsParams{Cursor: cursor})
		if err != nil {
			return nil, fmt.Errorf("MCP tool discovery failed: %s", localexec.Redact(err.Error(), credential, env))
		}
		for _, tool := range page.Tools {
			if tool == nil || tool.Name == "" || seen[tool.Name] || len(tools) >= maxTools {
				return nil, fmt.Errorf("%w: invalid or oversized MCP tool catalog", domain.ErrInvalid)
			}
			seen[tool.Name] = true
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil || len(schema) == 0 || schema[0] != '{' {
				return nil, fmt.Errorf("%w: invalid MCP input schema", domain.ErrInvalid)
			}
			tools = append(tools, domain.ToolDefinition{Name: tool.Name, RemoteName: tool.Name, Description: tool.Description, Schema: schema, Kind: "mcp"})
		}
		cursor = page.NextCursor
		if cursor == "" {
			return tools, nil
		}
		if cursors[cursor] || len(cursors) >= maxTools {
			return nil, fmt.Errorf("%w: invalid MCP tool catalog pagination", domain.ErrInvalid)
		}
		cursors[cursor] = true
	}
}

func (e *Executor) Inspect(ctx context.Context, in domain.Invocation) (domain.ToolResult, bool) {
	return e.journal.Inspect(ctx, in)
}

func (e *Executor) Execute(ctx context.Context, in domain.Invocation) domain.ToolResult {
	return e.journal.RunOnce(ctx, in, func() domain.ToolResult { return e.execute(ctx, in) })
}

func (e *Executor) execute(ctx context.Context, in domain.Invocation) domain.ToolResult {
	var cfg domain.MCPConfig
	if err := json.Unmarshal(in.Resource.Data, &cfg); err != nil {
		return domain.ToolResult{State: "failed", Text: "invalid MCP configuration"}
	}
	name := in.Call.Definition.RemoteName
	if name == "" {
		return domain.ToolResult{State: "failed", Text: "MCP tool name is missing"}
	}
	args := map[string]json.RawMessage{}
	if len(in.Call.Arguments) > 0 {
		if err := json.Unmarshal(in.Call.Arguments, &args); err != nil || args == nil {
			return domain.ToolResult{State: "failed", Text: "MCP tool arguments must be an object"}
		}
	}
	if len(cfg.Tools) > 0 && !advertised(cfg.Tools, name) {
		return domain.ToolResult{State: "failed", Text: "MCP tool is unavailable in the recorded configuration"}
	}
	identity, _ := json.Marshal([]any{in.Run.Tenant, in.Run.ConversationID, in.Resource.ID, in.Resource.Version, cfg, in.Credential, in.Env})
	digest := sha256.Sum256(identity)
	key := hex.EncodeToString(digest[:])
	dir := filepath.Join(e.root, "workspaces", in.Run.Tenant, in.Run.ConversationID)
	s, err := e.acquire(ctx, key, cfg, in.Credential, in.Env, dir)
	if err != nil {
		return domain.ToolResult{State: "failed", Text: err.Error()}
	}

	if ctx.Err() != nil {
		e.release(key, s, false)
		return domain.ToolResult{State: "failed", Text: "MCP invocation canceled before tool request"}
	}
	result, err := s.client.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		e.release(key, s, true)
		return domain.ToolResult{State: "unknown", Text: "MCP call has no verified result: " + localexec.Redact(err.Error(), in.Credential, in.Env)}
	}
	e.release(key, s, false)
	if result == nil || result.NeedsInput() {
		return domain.ToolResult{State: "unknown", Text: "MCP call has no terminal result"}
	}
	state := "succeeded"
	if result.IsError {
		state = "failed"
	}
	text := localexec.Redact(formatResult(result), in.Credential, in.Env)
	if len(text) > maxResultText {
		text = text[:maxResultText] + "\n[output truncated]"
	}
	return domain.ToolResult{State: state, Text: strings.ToValidUTF8(text, "�")}
}

func advertised(tools []domain.ToolDefinition, name string) bool {
	for _, tool := range tools {
		if tool.RemoteName == name || tool.RemoteName == "" && tool.Name == name {
			return true
		}
	}
	return false
}

func formatResult(result *sdk.CallToolResult) string {
	var content []string
	for _, part := range result.Content {
		if text, ok := part.(*sdk.TextContent); ok {
			content = append(content, text.Text)
			continue
		}
		if data, err := json.Marshal(part); err == nil {
			content = append(content, string(data))
		}
	}
	if result.StructuredContent != nil {
		if data, err := json.Marshal(result.StructuredContent); err == nil && (len(content) != 1 || content[0] != string(data)) {
			content = append(content, string(data))
		}
	}
	return strings.Join(content, "\n")
}

func (e *Executor) acquire(ctx context.Context, key string, cfg domain.MCPConfig, credential string, env map[string]string, dir string) (*session, error) {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil, errors.New("MCP executor is closed")
	}
	if current := e.sessions[key]; current != nil {
		current.active++
		if current.idle != nil {
			current.idle.Stop()
			current.idle = nil
		}
		e.mu.Unlock()
		return current, nil
	}
	e.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	client, err := connect(ctx, cfg, credential, env, dir)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		client.Close()
		return nil, errors.New("MCP executor is closed")
	}
	if current := e.sessions[key]; current != nil {
		current.active++
		if current.idle != nil {
			current.idle.Stop()
			current.idle = nil
		}
		e.mu.Unlock()
		client.Close()
		return current, nil
	}
	current := &session{client: client, active: 1}
	e.sessions[key] = current
	e.mu.Unlock()
	return current, nil
}

func (e *Executor) release(key string, s *session, broken bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sessions[key] != s {
		return
	}
	s.active--
	if broken {
		delete(e.sessions, key)
		go s.client.Close()
		return
	}
	if s.active != 0 {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(sessionIdle, func() {
		e.mu.Lock()
		if e.sessions[key] != s || s.active != 0 || s.idle != timer {
			e.mu.Unlock()
			return
		}
		delete(e.sessions, key)
		e.mu.Unlock()
		s.client.Close()
	})
	s.idle = timer
}

func (e *Executor) Close() error {
	e.mu.Lock()
	sessions := e.sessions
	e.sessions = nil
	e.closed = true
	for _, current := range sessions {
		if current.idle != nil {
			current.idle.Stop()
		}
	}
	e.mu.Unlock()
	var err error
	for _, current := range sessions {
		err = errors.Join(err, current.client.Close())
	}
	return err
}

func connect(ctx context.Context, cfg domain.MCPConfig, credential string, env map[string]string, dir string) (*sdk.ClientSession, error) {
	var transport sdk.Transport
	switch strings.TrimSpace(strings.ToLower(cfg.Mode)) {
	case "", "http", "streamable", "streamable_http", "streamable-http":
		u, err := url.Parse(cfg.Endpoint)
		if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("%w: invalid MCP HTTP endpoint", domain.ErrInvalid)
		}
		headers := make(http.Header)
		for name, value := range cfg.Headers {
			name = http.CanonicalHeaderKey(name)
			switch name {
			case "Authorization", "Host", "Content-Type", "Content-Length", "Transfer-Encoding", "Accept", "Mcp-Session-Id", "Mcp-Protocol-Version", "Idempotency-Key", "X-Idempotency-Key":
				return nil, fmt.Errorf("%w: MCP HTTP header is managed by the adapter", domain.ErrInvalid)
			}
			if name == "" || strings.ContainsAny(name+value, "\r\n\x00") {
				return nil, fmt.Errorf("%w: invalid MCP HTTP header", domain.ErrInvalid)
			}
			headers.Set(name, value)
		}
		if credential != "" {
			headers.Set("Authorization", "Bearer "+credential)
		}
		transport = &sdk.StreamableClientTransport{
			Endpoint: u.String(), MaxRetries: -1, DisableStandaloneSSE: true, MaxEventSize: 4 << 20,
			HTTPClient: &http.Client{
				Transport:     headerTransport{headers: headers},
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			},
		}
	case "stdio":
		if strings.TrimSpace(cfg.Command) == "" {
			return nil, fmt.Errorf("%w: MCP stdio command is required", domain.ErrInvalid)
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, errors.New("could not prepare MCP stdio workspace")
		}
		cmd := exec.Command(cfg.Command, cfg.Args...)
		cmd.Dir = dir
		processPath := os.Getenv("PATH")
		if processPath == "" {
			processPath = "/usr/local/bin:/usr/bin:/bin"
		}
		variables := map[string]string{"PATH": processPath, "HOME": dir, "TMPDIR": dir, "LANG": "C.UTF-8"}
		if credential != "" {
			variables["AGENT_MCP_CREDENTIAL"] = credential
		}
		for name, value := range env {
			if _, reserved := variables[name]; reserved || name == "" || name == "PWD" || strings.ContainsAny(name, "=\x00") {
				return nil, fmt.Errorf("%w: invalid MCP stdio environment variable", domain.ErrInvalid)
			}
			variables[name] = value
		}
		for name, value := range variables {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
		transport = &sdk.CommandTransport{Command: cmd, TerminateDuration: 300 * time.Millisecond}
	default:
		return nil, fmt.Errorf("%w: unsupported MCP transport", domain.ErrInvalid)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "agent-core", Version: "1"}, nil)
	result, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("MCP connection failed: %s", localexec.Redact(err.Error(), credential, env))
	}
	return result, nil
}

type headerTransport struct{ headers http.Header }

func (t headerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	copy := request.Clone(request.Context())
	for key, values := range t.headers {
		copy.Header[key] = values
	}
	return http.DefaultTransport.RoundTrip(copy)
}
