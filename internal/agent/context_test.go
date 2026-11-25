package agent_test

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func contextConfig() core.AgentConfig {
	return core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "binding", Version: "v1", SystemPrompt: "Answer questions.", MaxAttempts: 3, MaxSteps: 10, MaxRunSeconds: 10, Model: core.ModelConfig{ContextWindow: 2048, MaxOutputTokens: 128}, Context: core.ContextPolicy{SummaryTokens: 256, KeepRecentTokens: 256, SafetyTokens: 128}}
}
func TestRuntimeAutomaticallyCompactsWithoutDeletingHistory(t *testing.T) {
	s := store(t)
	cfg := contextConfig()
	var summaries atomic.Int32
	start(t, s, providerFunc(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Purpose == "compaction" {
			summaries.Add(1)
			return core.ModelResponse{Text: "Goal: answer questions. Completed: prior answers. Remaining: current question. Uncertainties: none.", FinishReason: "stop", Usage: core.Usage{TotalTokens: 2}}, nil
		}
		size := 0
		for _, m := range q.Messages {
			size += len(m.Content)
		}
		if size > 1700 {
			return core.ModelResponse{}, core.Conflict("MODEL_CONTEXT_OVERFLOW", "fixture context exceeded")
		}
		return core.ModelResponse{Text: strings.Repeat("a", 300), FinishReason: "stop", Usage: core.Usage{TotalTokens: 1}}, nil
	}), 1)
	first := submitConfigured(t, s, cfg)
	wait(t, s, first, "succeeded")
	for i := 1; i < 10; i++ {
		r, _, e := s.SubmitRun(context.Background(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "service"}, first.ConversationID, core.CreateRun{SourceRequestID: fmt.Sprint(i), Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: strings.Repeat("q", 300)}}}}, fmt.Sprint(i), cfg)
		if e != nil {
			t.Fatal(e)
		}
		done := wait(t, s, r, "succeeded")
		if done.CompactionCount > 0 && done.Usage.TotalTokens < 3 {
			t.Fatal("summary usage was omitted", done)
		}
	}
	raw, e := s.Messages(context.Background(), "a", first.ConversationID, 0, 100)
	if e != nil || len(raw) != 20 || summaries.Load() < 2 {
		t.Fatal("compaction not applied or deleted history", len(raw), summaries.Load(), e)
	}
}
func TestSummaryFailureAndCancellationPreserveCommittedContext(t *testing.T) {
	for _, cancelSummary := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelSummary), func(t *testing.T) {
			s := store(t)
			cfg := contextConfig()
			entered := make(chan struct{})
			var summaryCalls atomic.Int32
			start(t, s, providerFunc(func(ctx context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
				if q.Purpose == "compaction" {
					summaryCalls.Add(1)
					close(entered)
					if cancelSummary {
						<-ctx.Done()
						return core.ModelResponse{}, ctx.Err()
					}
					return core.ModelResponse{}, &core.Error{Code: "MODEL_PROTOCOL_ERROR", Message: "truncated summary", HTTPStatus: 502}
				}
				return core.ModelResponse{Text: strings.Repeat("a", 700), FinishReason: "stop"}, nil
			}), 1)
			first := submitConfigured(t, s, cfg)
			wait(t, s, first, "succeeded")
			r, _, e := s.SubmitRun(context.Background(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "service"}, first.ConversationID, core.CreateRun{SourceRequestID: "second", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: strings.Repeat("q", 700)}}}}, "second", cfg)
			if e != nil {
				t.Fatal(e)
			}
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("summary not requested")
			}
			expected := "failed"
			if cancelSummary {
				expected = "canceled"
				if _, _, e = s.RequestCancel(context.Background(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "service"}, r.ID, "cancel"); e != nil {
					t.Fatal(e)
				}
			}
			wait(t, s, r, expected)
			events, e := s.Events(context.Background(), "a", r.ConversationID, 0, 100)
			if e != nil {
				t.Fatal(e)
			}
			for _, event := range events.Items {
				if event.Type == "context.compacted" {
					t.Fatal("unsuccessful summary changed projection")
				}
			}
			if summaryCalls.Load() != 1 {
				t.Fatal("unbounded summary retry")
			}
		})
	}
}
func TestContextOverflowForcesOnlyOneRecovery(t *testing.T) {
	for _, repeated := range []bool{false, true} {
		t.Run(fmt.Sprint(repeated), func(t *testing.T) {
			s := store(t)
			cfg := contextConfig()
			cfg.Model.ContextWindow = 4096
			var summaries, overflows atomic.Int32
			start(t, s, providerFunc(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
				if q.Purpose == "compaction" {
					summaries.Add(1)
					return core.ModelResponse{Text: "Goal: continue conversation. Prior input answered.", FinishReason: "stop"}, nil
				}
				if strings.Contains(q.Messages[len(q.Messages)-1].Content, "OVERFLOW") {
					if n := overflows.Add(1); repeated || n == 1 {
						return core.ModelResponse{}, core.Conflict("MODEL_CONTEXT_OVERFLOW", "fixture overflow")
					}
				}
				return core.ModelResponse{Text: "answer", FinishReason: "stop"}, nil
			}), 1)
			first := submitConfigured(t, s, cfg)
			wait(t, s, first, "succeeded")
			r, _, e := s.SubmitRun(context.Background(), core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "service"}, first.ConversationID, core.CreateRun{SourceRequestID: "second", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "OVERFLOW"}}}}, "second", cfg)
			if e != nil {
				t.Fatal(e)
			}
			expected := "succeeded"
			if repeated {
				expected = "failed"
			}
			done := wait(t, s, r, expected)
			if summaries.Load() != 1 || overflows.Load() != 2 || done.ContextOverflowRecoveries != 1 {
				t.Fatal("overflow recovery was not finite", summaries.Load(), overflows.Load(), done)
			}
		})
	}
}

type largeOutputExecutor struct{ durableExecutor }

func (*largeOutputExecutor) Execute(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Stdout: strings.Repeat("result ", 300)}, nil
}
func TestToolLoopCompactsOnlyAfterCompleteResults(t *testing.T) {
	s := store(t)
	cfg := contextConfig()
	cfg.Model.ContextWindow = 8192
	cfg.Context.SummaryTokens = 512
	cfg.Context.KeepRecentTokens = 1024
	var steps, summaries atomic.Int32
	startWithTools(t, s, providerFunc(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Purpose == "compaction" {
			summaries.Add(1)
			return core.ModelResponse{Text: "Goal: finish computation. Prior tools returned results; do not repeat them. Remaining: answer.", FinishReason: "stop"}, nil
		}
		if steps.Add(1) <= 3 {
			return call("shell", `{"command":"compute"}`), nil
		}
		return core.ModelResponse{Text: "complete", FinishReason: "stop"}, nil
	}), &largeOutputExecutor{})
	r := submitConfigured(t, s, cfg)
	done := wait(t, s, r, "succeeded")
	if summaries.Load() == 0 || done.CompactionCount == 0 {
		t.Fatal("long tool history was not compacted", done)
	}
	messages, e := s.Messages(context.Background(), "a", r.ConversationID, 0, 100)
	if e != nil || len(messages) != 8 {
		t.Fatal("tool state was removed by summary", len(messages), e)
	}
}
func TestRuntimeRejectsFixedContextBeforeCallingModel(t *testing.T) {
	s := store(t)
	cfg := contextConfig()
	cfg.SystemPrompt = strings.Repeat("instructions", 1000)
	var calls atomic.Int32
	start(t, s, providerFunc(func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
		calls.Add(1)
		return core.ModelResponse{Text: "unexpected", FinishReason: "stop"}, nil
	}), 1)
	r := submitConfigured(t, s, cfg)
	done := wait(t, s, r, "failed")
	if calls.Load() != 0 || done.Error.Code != "CONTEXT_FIXED_TOO_LARGE" {
		t.Fatal("oversized fixed context reached provider", calls.Load(), done)
	}
}
