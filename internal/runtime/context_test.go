package runtime

import (
	"gitlab.yosein.com/shawn/agent-core/internal/domain"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAgentPolicyRespectsSelectedModelAndOutput(t *testing.T) {
	p, e := EffectivePolicy(domain.Policy{MaxContext: 12000, MaxOutput: 1000, MaxModelCalls: 3}, 8000)
	if e != nil || p.MaxContext != 8000 || p.MaxModelCalls != 3 || p.MaxToolCalls != 24 || InputBudget(p) != 6300 {
		t.Fatalf("wrong policy: %+v %v", p, e)
	}
	if _, e = EffectivePolicy(domain.Policy{MaxContext: 1000, MaxOutput: 950}, 1000); e == nil {
		t.Fatal("accepted an unusable input budget")
	}
}
func TestCompactionCutPreservesRecentWholeTurns(t *testing.T) {
	m := []domain.Message{{Seq: 1, RunID: "old", Role: "user"}, {Seq: 2, RunID: "old", Role: "assistant", Tools: []domain.ToolCall{{ID: "x"}}}, {Seq: 3, RunID: "old", Role: "tool", ToolID: "x"}, {Seq: 4, RunID: "recent", Role: "user"}, {Seq: 5, RunID: "recent", Role: "assistant"}, {Seq: 6, RunID: "now", Role: "user"}}
	if n := CompactionCut(m, 2); n != 3 {
		t.Fatalf("expected cutoff after complete tool batch, got %d", n)
	}
	if n := CompactionCut(m[:3], 1); n != 0 {
		t.Fatal("compacted the active turn")
	}
	p := projectMessages([]domain.Message{{Role: "tool", Text: strings.Repeat("表", 1000), ToolID: "x"}})
	if len(p[0].Text) >= 3000 || !utf8.ValidString(p[0].Text) || !strings.Contains(p[0].Text, "x") {
		t.Fatal("invalid tool projection")
	}
}

func TestSummaryInputOnlyCoversCompleteGroupsThatFit(t *testing.T) {
	messages := []domain.Message{
		{RunID: "a", Role: "user", Text: "first objective"},
		{RunID: "a", Role: "assistant", Tools: []domain.ToolCall{{ID: "result-1", Name: "file_read", Arguments: []byte(`{"path":"paper"}`)}}},
		{RunID: "a", Role: "tool", ToolID: "result-1", Text: "first result"},
		{RunID: "b", Role: "user", Text: strings.Repeat("second objective ", 80)},
		{RunID: "b", Role: "assistant", Text: "second answer"},
	}
	n, summary := summaryInput(messages, 250)
	if n != 3 || !strings.Contains(summary, "result-1") || !strings.Contains(summary, "first result") || strings.Contains(summary, "second objective") {
		t.Fatalf("covered %d messages in output %q", n, summary)
	}
	n, _ = summaryInput(messages, 10)
	if n != 0 {
		t.Fatalf("covered a partial group: %d", n)
	}
}
