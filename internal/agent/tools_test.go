package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/agent"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
)

func submitConfigured(t *testing.T, s *storemysql.Store, cfg core.AgentConfig) core.Run {
	t.Helper()
	p := core.Principal{TenantID: cfg.TenantID, SubjectType: "application", SubjectID: "service"}
	c, _, e := s.CreateConversation(context.Background(), p, core.CreateConversation{BindingID: cfg.BindingID, AgentID: cfg.AgentID}, core.NewID("key"))
	if e != nil {
		t.Fatal(e)
	}
	r, _, e := s.SubmitRun(context.Background(), p, c.ID, core.CreateRun{SourceRequestID: core.NewID("source"), Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "create report"}}}}, core.NewID("key"), cfg)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func startWithTools(t *testing.T, s *storemysql.Store, p core.ModelProvider, tools core.ToolExecutor) *agent.Runtime {
	t.Helper()
	r := agent.New(s, p, agent.Options{MaxActive: 2, PollInterval: 5 * time.Millisecond, LeaseDuration: 300 * time.Millisecond, Tools: tools})
	r.Start(context.Background())
	t.Cleanup(func() { r.Close(context.Background()) })
	return r
}
func call(name, args string) core.ModelResponse {
	return core.ModelResponse{ToolCalls: []core.ToolCall{{ID: core.NewID("call"), Name: name, Arguments: args}}, FinishReason: "tool_calls"}
}
func TestRealDockerAgentGeneratesCorrectsAndPublishes(t *testing.T) {
	socket := os.Getenv("CCLOW_TEST_DOCKER_SOCKET")
	if socket == "" {
		t.Skip("requires real Docker")
	}
	s := store(t)
	root, e := filepath.Abs("../../.superpowers/docker-integration")
	if e != nil {
		t.Fatal(e)
	}
	os.MkdirAll(root, 0700)
	root, e = os.MkdirTemp(root, "loop-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	files, e := artifact.NewLocal(root)
	if e != nil {
		t.Fatal(e)
	}
	docker, e := environment.NewDocker(environment.Options{Artifacts: files, Socket: socket, DataRoot: root})
	if e != nil {
		t.Fatal(e)
	}
	tools := &recordingExecutor{ToolExecutor: docker}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "binding", MaxAttempts: 3, MaxSteps: 10, MaxRunSeconds: 20, Execution: &core.ExecutionConfig{Image: os.Getenv("CCLOW_TEST_EXECUTOR_IMAGE"), UID: os.Getuid(), GID: os.Getgid(), MemoryMiB: 128, CPUMillis: 1000, PIDs: 32, TimeoutSeconds: 5, Network: "none"}}
	r := submitConfigured(t, s, cfg)
	var calls atomic.Int32
	model := providerFunc(func(_ context.Context, req core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if len(req.Tools) != 5 {
			t.Errorf("tools not advertised %v", req.Tools)
		}
		step := calls.Add(1)
		switch step {
		case 1:
			return core.ModelResponse{ToolCalls: []core.ToolCall{{ID: "write", Name: "write_file", Arguments: `{"path":"report.py","content":"print(sum(1,2))\\n"}`}, {ID: "execute", Name: "shell", Arguments: `{"command":"python3 report.py"}`}}, FinishReason: "tool_calls"}, nil
		case 2:
			last := req.Messages[len(req.Messages)-1]
			var failed core.ToolResult
			if last.Role != "tool" || last.ToolCallID != "execute" || json.Unmarshal([]byte(last.Content), &failed) != nil || failed.ExitCode == 0 {
				t.Errorf("nonzero shell result not available to model: tool history=%+v", req.Messages)
			}
			return call("write_file", `{"path":"report.py","content":"print(sum([1,2]))\n"}`), nil
		case 3:
			return call("shell", `{"command":"python3 report.py > report.txt; cat report.txt"}`), nil
		case 4:
			if !strings.Contains(req.Messages[len(req.Messages)-1].Content, `3\n`) {
				t.Error("script output missing")
			}
			return call("publish_artifact", `{"path":"report.txt","filename":"report.txt"}`), nil
		default:
			return core.ModelResponse{Text: "report created", FinishReason: "stop"}, nil
		}
	})
	startWithTools(t, s, model, tools)
	done := wait(t, s, r, "succeeded")
	if len(done.ArtifactIDs) != 1 {
		t.Fatal("published artifact missing", done)
	}
	if done.ModelStepCount != 5 || done.AttemptCount != 5 {
		t.Fatal("step and attempt budgets confused", done)
	}
	tools.mu.Lock()
	defer tools.mu.Unlock()
	for _, v := range tools.invocations {
		t.Cleanup(func() { docker.RemoveTask(context.Background(), v, cfg) })
	}
}

type recordingExecutor struct {
	core.ToolExecutor
	mu          sync.Mutex
	invocations []core.ToolInvocation
}

func (e *recordingExecutor) Prepare(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	e.mu.Lock()
	e.invocations = append(e.invocations, v)
	e.mu.Unlock()
	return e.ToolExecutor.Prepare(ctx, v, cfg)
}

type durableExecutor struct {
	mu        sync.Mutex
	started   map[string]bool
	entered   chan struct{}
	release   chan struct{}
	starts    int
	uncertain bool
}

func (e *durableExecutor) Definitions(core.AgentConfig) []core.ToolDefinition {
	return []core.ToolDefinition{{Name: "shell", Parameters: json.RawMessage(`{"type":"object"}`)}}
}
func (e *durableExecutor) Prepare(context.Context, core.ToolInvocation, core.AgentConfig) error {
	return nil
}
func (e *durableExecutor) Execute(ctx context.Context, v core.ToolInvocation, _ core.AgentConfig) (core.ToolResult, error) {
	e.mu.Lock()
	if e.started == nil {
		e.started = map[string]bool{}
	}
	if !e.started[v.ID] {
		e.started[v.ID] = true
		e.starts++
		close(e.entered)
	}
	e.mu.Unlock()
	if e.uncertain {
		return core.ToolResult{}, core.Conflict("EXECUTION_UNKNOWN", "remote operation cannot be confirmed")
	}
	select {
	case <-e.release:
		return core.ToolResult{Stdout: "original operation"}, nil
	case <-ctx.Done():
		return core.ToolResult{}, ctx.Err()
	}
}
func (e *durableExecutor) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{}, core.Conflict("EXECUTION_UNKNOWN", "cannot confirm cancellation")
}
func TestRuntimeResumesExistingToolBeforeCallingModel(t *testing.T) {
	s := store(t)
	r := input(t, s, "a", "", "operate")
	exec := &durableExecutor{entered: make(chan struct{}), release: make(chan struct{})}
	var models atomic.Int32
	p := providerFunc(func(_ context.Context, req core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		models.Add(1)
		if req.Messages[len(req.Messages)-1].Role != "tool" {
			return call("shell", `{"command":"export"}`), nil
		}
		return core.ModelResponse{Text: "complete", FinishReason: "stop"}, nil
	})
	first := startWithTools(t, s, p, exec)
	select {
	case <-exec.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("tool not entered")
	}
	if e := first.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
	second := startWithTools(t, s, p, exec)
	_ = second
	close(exec.release)
	wait(t, s, r, "succeeded")
	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.starts != 1 || models.Load() != 2 {
		t.Fatal("side effect repeated", exec.starts, models.Load())
	}
}
func TestRuntimeUnknownExecutionBlocksConversation(t *testing.T) {
	s := store(t)
	r := input(t, s, "a", "", "operate")
	follow := input(t, s, "a", r.ConversationID, "follow")
	exec := &durableExecutor{entered: make(chan struct{}), release: make(chan struct{}), uncertain: true}
	startWithTools(t, s, providerFunc(func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
		return call("shell", `{"command":"write data"}`), nil
	}), exec)
	wait(t, s, r, "needs_attention")
	next, e := s.GetRun(context.Background(), "a", follow.ID)
	if e != nil || next.Status != "queued" {
		t.Fatal("follow-up advanced after unknown side effect", next, e)
	}
}

func TestRuntimeUnconfirmedToolCancellationBlocksFollowup(t *testing.T) {
	s := store(t)
	r := input(t, s, "a", "", "operate")
	follow := input(t, s, "a", r.ConversationID, "follow")
	exec := &durableExecutor{entered: make(chan struct{}), release: make(chan struct{})}
	startWithTools(t, s, providerFunc(func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
		return call("shell", `{"command":"write data"}`), nil
	}), exec)
	select {
	case <-exec.entered:
	case <-time.After(time.Second):
		t.Fatal("not executing")
	}
	_, _, e := s.RequestCancel(context.Background(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "service"}, r.ID, "cancel")
	if e != nil {
		t.Fatal(e)
	}
	wait(t, s, r, "needs_attention")
	next, e := s.GetRun(context.Background(), "a", follow.ID)
	if e != nil || next.Status != "queued" {
		t.Fatal("follow-up bypassed unconfirmed cancellation", next, e)
	}
}

type preparingExecutor struct {
	durableExecutor
	preparing chan struct{}
}

func (e *preparingExecutor) Prepare(ctx context.Context, _ core.ToolInvocation, _ core.AgentConfig) error {
	close(e.preparing)
	<-ctx.Done()
	return ctx.Err()
}
func TestCancellationDuringPrepareClosesEveryToolCall(t *testing.T) {
	for _, count := range []int{1, 2} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			s := store(t)
			r := input(t, s, "a", "", "operate")
			exec := &preparingExecutor{preparing: make(chan struct{})}
			startWithTools(t, s, providerFunc(func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
				calls := []core.ToolCall{}
				for i := range count {
					calls = append(calls, core.ToolCall{ID: fmt.Sprint(i), Name: "shell", Arguments: `{"command":"operation"}`})
				}
				return core.ModelResponse{ToolCalls: calls, FinishReason: "tool_calls"}, nil
			}), exec)
			select {
			case <-exec.preparing:
			case <-time.After(time.Second):
				t.Fatal("prepare not entered")
			}
			if _, _, e := s.RequestCancel(context.Background(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "service"}, r.ID, "cancel"); e != nil {
				t.Fatal(e)
			}
			wait(t, s, r, "canceled")
			history, e := s.Messages(context.Background(), "a", r.ConversationID, 0, 100)
			if e != nil {
				t.Fatal(e)
			}
			if len(history) != 2+count {
				t.Fatalf("unpaired canceled tool call: %+v", history)
			}
			for _, m := range history[2:] {
				if m.Role != "tool" || !strings.Contains(core.Input{Content: m.Content}.Text(), `"canceled":true`) {
					t.Fatal("missing explicit canceled tool result", m)
				}
			}
		})
	}
}
