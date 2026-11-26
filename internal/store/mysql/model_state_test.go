package mysql_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
)

func TestPrivateModelStateSurvivesToolRecoveryAndFinalResponse(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	submit(t, s, c, "use tool", "first")
	claim, err := s.Claim(ctx, "first", 100*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Admit(ctx, claim.Lease); err != nil {
		t.Fatal(err)
	}
	defs := []core.ToolDefinition{{Name: "read_file", Parameters: json.RawMessage(`{"type":"object"}`)}}
	a, err := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{Tools: defs})
	if err != nil {
		t.Fatal(err)
	}
	state := json.RawMessage(`{"private":"private-model-state"}`)
	if err = s.CommitToolBatch(ctx, claim.Lease, a, core.ModelResponse{ToolCalls: []core.ToolCall{{ID: "call1", Name: "read_file", Arguments: `{}`}}, FinishReason: "tool_calls", ModelState: state}, defs); err != nil {
		t.Fatal(err)
	}
	reopened, err := storemysql.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	time.Sleep(120 * time.Millisecond)
	recovered, err := reopened.Claim(ctx, "second", time.Second)
	if err != nil || recovered == nil {
		t.Fatal(recovered, err)
	}
	pending, err := reopened.PendingTools(ctx, recovered.Lease)
	if err != nil || len(pending) != 1 {
		t.Fatal(pending, err)
	}
	if err = reopened.CommitToolResult(ctx, recovered.Lease, pending[0].ID, core.ToolResult{Stdout: "file contents"}); err != nil {
		t.Fatal(err)
	}
	history, err := reopened.Admit(ctx, recovered.Lease)
	if err != nil || len(history) != 3 {
		t.Fatal("lost tool continuation after restart", history, err)
	}
	var toolState map[string]string
	if json.Unmarshal(history[1].ModelState, &toolState) != nil || toolState["private"] != "private-model-state" {
		t.Fatal("tool state content was lost")
	}
	a, err = reopened.StartAttempt(ctx, recovered.Lease, core.ModelRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if err = reopened.CommitResponse(ctx, recovered.Lease, a, core.ModelResponse{Text: "done", FinishReason: "stop", ModelState: state}); err != nil {
		t.Fatal(err)
	}
	history, err = reopened.Messages(ctx, "a", c.ID, 0, 100)
	if err != nil || len(history) != 4 {
		t.Fatal("lost final continuation", history, err)
	}
	var finalState map[string]string
	if json.Unmarshal(history[3].ModelState, &finalState) != nil || finalState["private"] != "private-model-state" {
		t.Fatal("final state content was lost")
	}
	raw, _ := json.Marshal(history)
	if strings.Contains(string(raw), "private-model-state") {
		t.Fatal("history exposed private state")
	}
	events, err := reopened.Events(ctx, "a", c.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(events)
	if strings.Contains(string(raw), "private-model-state") {
		t.Fatal("event exposed private state")
	}
	if _, err = reopened.Messages(ctx, "b", c.ID, 0, 100); core.AsError(err).HTTPStatus != 404 {
		t.Fatal("cross-tenant state access", err)
	}
}
