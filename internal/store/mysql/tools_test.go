package mysql_test

import (
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func TestDurableToolBatchRecoveryAndPairedResults(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	run := submit(t, s, c, "make report", "first")
	claim, e := s.Claim(ctx, "one", 100*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Admit(ctx, claim.Lease); e != nil {
		t.Fatal(e)
	}
	request := core.ModelRequest{Tools: []core.ToolDefinition{{Name: "shell", Route: &core.ToolRoute{Adapter: "fixture", Name: "shell", Version: "v1"}, Parameters: []byte(`{"type":"object","properties":{"z":{"type":"string"},"a":{"type":"string"}}}`)}}}
	a, e := s.StartAttempt(ctx, claim.Lease, request)
	if e != nil {
		t.Fatal(e)
	}
	response := core.ModelResponse{ToolCalls: []core.ToolCall{{ID: "call1", Name: "shell", Arguments: `{"command":"cli export"}`}, {ID: "call2", Name: "shell", Arguments: `{"command":"python script.py"}`}}, FinishReason: "tool_calls"}
	if e = s.CommitToolBatch(ctx, claim.Lease, a, response, request.Tools); e != nil {
		t.Fatal(e)
	}
	pending, e := s.PendingTools(ctx, claim.Lease)
	if e != nil || len(pending) != 2 {
		t.Fatal(pending, e)
	}
	if pending[0].Definition.Route == nil || pending[0].Definition.Route.Version != "v1" {
		t.Fatal("declaration not persisted", pending)
	}
	if pending[0].ToolCall.ID != "call1" || pending[1].Position != 1 {
		t.Fatal(pending)
	}
	if e = s.AuthorizeToolStart(ctx, claim.Lease, pending[0].ID); e != nil {
		t.Fatal(e)
	}
	time.Sleep(120 * time.Millisecond)
	recovered, e := s.Claim(ctx, "two", time.Second)
	if e != nil || recovered.Run.ID != run.ID {
		t.Fatal(recovered, e)
	}
	again, e := s.PendingTools(ctx, recovered.Lease)
	if e != nil || again[0].ID != pending[0].ID || !again[0].StartAuthorized {
		t.Fatal(again, e)
	}
	if e = s.CommitToolResult(ctx, claim.Lease, pending[0].ID, core.ToolResult{Stdout: "old"}); e != core.ErrLeaseLost {
		t.Fatal("stale result committed", e)
	}
	result := core.ToolResult{Stdout: "exported", ExitCode: 0}
	if e = s.CommitToolResult(ctx, recovered.Lease, pending[0].ID, result); e != nil {
		t.Fatal(e)
	}
	if e = s.CommitToolResult(ctx, recovered.Lease, pending[0].ID, result); e != nil {
		t.Fatal("replayed collection", e)
	}
	if e = s.CommitToolResult(ctx, recovered.Lease, pending[0].ID, core.ToolResult{Stdout: "changed"}); core.AsError(e).Code != "TOOL_RESULT_CONFLICT" {
		t.Fatal("overwritten tool result", e)
	}
	if _, e = s.StartAttempt(ctx, recovered.Lease, request); core.AsError(e).Code != "PENDING_TOOLS" {
		t.Fatal("model ran before full batch", e)
	}
	if e = s.CommitToolResult(ctx, recovered.Lease, pending[1].ID, core.ToolResult{Stderr: "bad argument", ExitCode: 2}); e != nil {
		t.Fatal(e)
	}
	history, e := s.Admit(ctx, recovered.Lease)
	if e != nil {
		t.Fatal(e)
	}
	if len(history) != 4 || len(history[1].ToolCalls) != 2 || history[2].ToolCallID != "call1" || history[3].ToolCallID != "call2" {
		t.Fatal("unpaired history", history)
	}
	next, e := s.StartAttempt(ctx, recovered.Lease, request)
	if e != nil || next.Number != 2 {
		t.Fatal(next, e)
	}
}
func TestUnknownToolExecutionBlocksFollowups(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	submit(t, s, c, "write business data", "first")
	follow := submit(t, s, c, "another operation", "next")
	claim, e := s.Claim(ctx, "one", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Admit(ctx, claim.Lease); e != nil {
		t.Fatal(e)
	}
	if e = s.Finish(ctx, claim.Lease, "needs_attention", core.Conflict("EXECUTION_UNKNOWN", "unable to confirm external operation")); e != nil {
		t.Fatal(e)
	}
	if other, e := s.Claim(ctx, "two", time.Second); e != nil || other != nil {
		t.Fatal("blocked conversation advanced", other, e)
	}
	r, e := s.GetRun(ctx, "a", claim.Run.ID)
	if e != nil || r.FinishedAt != nil || r.Terminal() {
		t.Fatal("uncertain run presented as terminal", r, e)
	}
	queued, e := s.GetRun(ctx, "a", follow.ID)
	if e != nil || queued.Status != "queued" {
		t.Fatal(queued, e)
	}
}
