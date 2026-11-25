package context_test

import (
	"strings"
	"testing"

	contextbuilder "github.com/XiBeiChuiWang/cclow/internal/context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func config() core.AgentConfig {
	return core.AgentConfig{SystemPrompt: "host instructions", Model: core.ModelConfig{ContextWindow: 2048, MaxOutputTokens: 256}, Context: core.ContextPolicy{SafetyTokens: 128, KeepRecentTokens: 400, SummaryTokens: 256, TriggerRatio: .8, MaxCompactions: 8}}
}
func message(seq, role, text string) core.Message {
	return core.Message{Seq: seq, Role: role, Content: []core.ContentBlock{{Type: "text", Text: text}}}
}
func TestContextBudgetsIncludeFixedToolsAndCurrentInput(t *testing.T) {
	b := contextbuilder.New(nil)
	cfg := config()
	state := core.ContextState{Messages: []core.Message{message("1", "user", strings.Repeat("x", 2000))}, LastMessageSeq: "1"}
	if _, e := b.Plan(cfg, state, nil, false); core.AsError(e).Code != "CONTEXT_INPUT_TOO_LARGE" {
		t.Fatal("oversized current input accepted", e)
	}
	cfg.SystemPrompt = strings.Repeat("system", 1000)
	if _, e := b.Plan(cfg, core.ContextState{}, nil, false); core.AsError(e).Code != "CONTEXT_FIXED_TOO_LARGE" {
		t.Fatal("fixed budget ignored", e)
	}
	cfg = config()
	if _, e := b.Plan(cfg, core.ContextState{}, []core.ToolDefinition{{Name: "large", Description: strings.Repeat("tool", 1000)}}, false); core.AsError(e).Code != "CONTEXT_FIXED_TOO_LARGE" {
		t.Fatal("tool definitions ignored", e)
	}
}
func TestCompactionPlanKeepsCompleteToolGroups(t *testing.T) {
	cfg := config()
	state := core.ContextState{LastMessageSeq: "7", Messages: []core.Message{message("1", "user", strings.Repeat("old ", 220)), message("2", "assistant", "answer"), message("3", "user", "use tools"), {Seq: "4", Role: "assistant", ToolCalls: []core.ToolCall{{ID: "one", Name: "shell", Arguments: `{}`}, {ID: "two", Name: "shell", Arguments: `{}`}}}, {Seq: "5", Role: "tool", ToolCallID: "one", Content: []core.ContentBlock{{Type: "text", Text: `{"stdout":"result"}`}}}, {Seq: "6", Role: "tool", ToolCallID: "two", Content: []core.ContentBlock{{Type: "text", Text: `{"stdout":"result"}`}}}, message("7", "user", "CURRENT INPUT")}}
	p, e := contextbuilder.New(nil).Plan(cfg, state, nil, true)
	if e != nil || !p.NeedsCompaction {
		t.Fatal(p, e)
	}
	if p.CoveredUntilSeq == "4" || p.CoveredUntilSeq == "5" || p.FirstKeptSeq == "5" || p.FirstKeptSeq == "6" {
		t.Fatal("tool batch split", p)
	}
	if p.CoveredUntilSeq == "7" {
		t.Fatal("current input was summarized")
	}
	if p.ExpectedLastMessageSeq != "7" || p.SummaryRequest.Purpose != "compaction" {
		t.Fatal("summary boundary not frozen", p)
	}
}
func TestUnpairedToolHistoryIsRejected(t *testing.T) {
	state := core.ContextState{Messages: []core.Message{{Seq: "1", Role: "assistant", ToolCalls: []core.ToolCall{{ID: "call", Name: "shell", Arguments: `{}`}}}, message("2", "user", "next")}}
	if _, e := contextbuilder.New(nil).Plan(config(), state, nil, false); core.AsError(e).Code != "INVALID_TOOL_HISTORY" {
		t.Fatal(e)
	}
}
