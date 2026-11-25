package mysql_test

import (
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"sync"
	"testing"
	"time"
)

func uncertainRun(t *testing.T, s *storemysql.Store) (core.Run, []core.ToolInvocation, core.Run) {
	t.Helper()
	c := conversation(t, s, "a", "")
	run := submit(t, s, c, "uncertain operation", "one")
	follow := submit(t, s, c, "follow-up", "two")
	claim, e := s.Claim(ctx, "worker", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s.Admit(ctx, claim.Lease)
	request := core.ModelRequest{Tools: []core.ToolDefinition{{Name: "shell", Parameters: []byte(`{"type":"object"}`)}}}
	a, e := s.StartAttempt(ctx, claim.Lease, request)
	if e != nil {
		t.Fatal(e)
	}
	response := core.ModelResponse{FinishReason: "tool_calls", ToolCalls: []core.ToolCall{{ID: "call-one", Name: "shell", Arguments: `{"command":"business cli"}`}, {ID: "call-two", Name: "shell", Arguments: `{"command":"later"}`}}}
	if e = s.CommitToolBatch(ctx, claim.Lease, a, response, request.Tools); e != nil {
		t.Fatal(e)
	}
	pending, e := s.PendingTools(ctx, claim.Lease)
	if e != nil || len(pending) != 2 {
		t.Fatal(pending, e)
	}
	if e = s.AuthorizeToolStart(ctx, claim.Lease, pending[0].ID); e != nil {
		t.Fatal(e)
	}
	if e = s.Finish(ctx, claim.Lease, "needs_attention", core.Conflict("EXECUTION_UNKNOWN", "outcome not confirmed")); e != nil {
		t.Fatal(e)
	}
	run, e = s.GetRun(ctx, "a", run.ID)
	if e != nil {
		t.Fatal(e)
	}
	return run, pending, follow
}
func TestResolutionConfirmationPairsHistoryWithoutReplay(t *testing.T) {
	s, dsn := setup(t)
	run, tools, _ := uncertainRun(t, s)
	command := core.ResolutionCommand{Action: "confirm_result", InvocationID: tools[0].ID, Reason: "Verified operation result in the business CLI", Result: &core.ToolResult{Stdout: "verified result", ExitCode: 0}}
	op, dup, e := s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(run), "confirm", command)
	if e != nil || dup || op.Status != "succeeded" {
		t.Fatal(op, e)
	}
	same, dup, e := s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(run), "confirm", command)
	if e != nil || !dup || same.ID != op.ID {
		t.Fatal(same, e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	history, e := reopened.ListResolutions(ctx, principal("a"), run.ID, core.ListOptions{})
	if e != nil || len(history.Items) != 1 || history.Items[0].Action != "confirm_result" {
		t.Fatal(history, e)
	}
	claim, e := reopened.Claim(ctx, "resume", time.Second)
	if e != nil || claim == nil || claim.Run.ID != run.ID {
		t.Fatal(claim, e)
	}
	pending, e := reopened.PendingTools(ctx, claim.Lease)
	if e != nil || len(pending) != 1 || pending[0].ID != tools[1].ID {
		t.Fatal("confirmed call was replayed", pending, e)
	}
	if e = reopened.CommitToolResult(ctx, claim.Lease, pending[0].ID, core.ToolResult{ExitCode: 0}); e != nil {
		t.Fatal(e)
	}
	messages, e := reopened.Admit(ctx, claim.Lease)
	if e != nil || len(messages) != 4 || messages[2].ToolCallID != "call-one" || messages[3].ToolCallID != "call-two" {
		t.Fatal(messages, e)
	}
}
func TestResolutionRetryCreatesFreshExecutionIdentity(t *testing.T) {
	s, _ := setup(t)
	run, tools, _ := uncertainRun(t, s)
	op, _, e := s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(run), "retry", core.ResolutionCommand{Action: "authorize_retry", InvocationID: tools[0].ID, Reason: "CLI idempotency check permits an explicit retry"})
	if e != nil {
		t.Fatal(op, e)
	}
	claim, e := s.Claim(ctx, "resume", time.Second)
	if e != nil || claim == nil {
		t.Fatal(claim, e)
	}
	pending, e := s.PendingTools(ctx, claim.Lease)
	if e != nil || len(pending) != 2 || pending[0].StartAuthorized || pending[0].ExecutionID() == tools[0].ExecutionID() || pending[0].ToolCall.ID != tools[0].ToolCall.ID {
		t.Fatal(pending, e)
	}
	attempts, e := s.ToolExecutionAttempts(ctx, "a", tools[0].ID)
	if e != nil || len(attempts) != 2 || attempts[0].State != "unknown" || attempts[1].ID != pending[0].ExecutionID() {
		t.Fatal(attempts, e)
	}
}
func TestResolutionTerminationAndAttentionCancellation(t *testing.T) {
	s, _ := setup(t)
	run, tools, follow := uncertainRun(t, s)
	canceled, _, e := s.RequestCancel(ctx, principal("a"), run.ID, "cancel")
	if e != nil || canceled.Status != "needs_attention" || !canceled.CancelRequested {
		t.Fatal("cancel hid a blocked Run", canceled, e)
	}
	if _, _, e = s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(canceled), "retry", core.ResolutionCommand{Action: "authorize_retry", InvocationID: tools[0].ID, Reason: "retry"}); core.AsError(e).Code != "RUN_CANCELING" {
		t.Fatal(e)
	}
	if _, _, e = s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(canceled), "terminate", core.ResolutionCommand{Action: "terminate", InvocationID: tools[0].ID, Reason: "Stop this task while retaining uncertainty"}); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetRun(ctx, "a", run.ID)
	if e != nil || saved.Status != "canceled" {
		t.Fatal(saved, e)
	}
	inv, e := s.GetRawToolInvocation(ctx, "a", tools[0].ID)
	if e != nil || core.ProjectTool(inv, saved.Status).Confirmation != "abandoned" {
		t.Fatal(inv, e)
	}
	next, e := s.Claim(ctx, "follow", time.Second)
	if e != nil || next == nil || next.Run.ID != follow.ID {
		t.Fatal(next, e)
	}
}
func TestResolutionScopePreconditionsAndConcurrentActions(t *testing.T) {
	s, _ := setup(t)
	run, tools, _ := uncertainRun(t, s)
	command := core.ResolutionCommand{Action: "confirm_result", InvocationID: tools[0].ID, Reason: "confirmed", Result: &core.ToolResult{ExitCode: 0}}
	for _, tc := range []struct {
		p      core.Principal
		tag    string
		cmd    core.ResolutionCommand
		status int
	}{{principal("b"), core.RunETag(run), command, 404}, {principal("a"), "", command, 428}, {principal("a"), `"stale"`, command, 412}, {principal("a"), core.RunETag(run), core.ResolutionCommand{Action: "resume", InvocationID: tools[0].ID, Reason: "bad"}, 400}} {
		if _, _, e := s.ResolveRun(ctx, tc.p, run.ID, tc.tag, core.NewID("key"), tc.cmd); core.AsError(e).HTTPStatus != tc.status {
			t.Fatal(e)
		}
	}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			_, _, e := s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(run), core.NewID("resolve"), command)
			results <- e
		})
	}
	wg.Wait()
	close(results)
	success := 0
	for e := range results {
		if e == nil {
			success++
		} else if core.AsError(e).HTTPStatus != 409 && core.AsError(e).HTTPStatus != 412 {
			t.Fatal(e)
		}
	}
	if success != 1 {
		t.Fatal("concurrent dispositions both committed", success)
	}
}

func TestCancelResolvedQueuedRunStillSettlesPendingCalls(t *testing.T) {
	s, _ := setup(t)
	run, tools, follow := uncertainRun(t, s)
	if _, _, e := s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(run), "confirm", core.ResolutionCommand{Action: "confirm_result", InvocationID: tools[0].ID, Reason: "verified", Result: &core.ToolResult{ExitCode: 0}}); e != nil {
		t.Fatal(e)
	}
	canceling, _, e := s.RequestCancel(ctx, principal("a"), run.ID, "cancel-after-resolution")
	if e != nil || canceling.Terminal() || canceling.Status != "canceling" {
		t.Fatal("resumed queued Run skipped tool settlement", canceling, e)
	}
	claim, e := s.Claim(ctx, "cancel-worker", time.Second)
	if e != nil || claim == nil || claim.Run.ID != run.ID {
		t.Fatal(claim, e)
	}
	if e = s.CommitToolResult(ctx, claim.Lease, tools[1].ID, core.ToolResult{Canceled: true, ExitCode: 130}); e != nil {
		t.Fatal(e)
	}
	if e = s.Finish(ctx, claim.Lease, "canceled", nil); e != nil {
		t.Fatal(e)
	}
	next, e := s.Claim(ctx, "follow", time.Second)
	if e != nil || next == nil || next.Run.ID != follow.ID {
		t.Fatal(next, e)
	}
	messages, e := s.Admit(ctx, next.Lease)
	if e != nil || len(messages) != 5 || messages[3].ToolCallID != "call-two" {
		t.Fatal("canceled resumed task left an orphan call", messages, e)
	}
}

func TestExplicitRetryCannotResetExhaustedRunBudget(t *testing.T) {
	s, dsn := setup(t)
	run, tools, _ := uncertainRun(t, s)
	old := time.Now().UTC().Add(-time.Hour)
	run.StartedAt = &old
	raw, _ := json.Marshal(run)
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("UPDATE runs SET data=? WHERE tenant_id='a' AND id=?", raw, run.ID); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetRun(ctx, "a", run.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(saved), "expired-retry", core.ResolutionCommand{Action: "authorize_retry", InvocationID: tools[0].ID, Reason: "retry after active budget exhausted"}); core.AsError(e).Code != "RUN_BUDGET_EXHAUSTED" {
		t.Fatal("retry reset an exhausted budget", e)
	}
}
func TestResolutionWriteFailureRollsBackSettlementAndUnblock(t *testing.T) {
	s, dsn := setup(t)
	run, tools, _ := uncertainRun(t, s)
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("CREATE TRIGGER fail_resolution BEFORE INSERT ON run_resolutions FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='injected resolution failure'"); e != nil {
		t.Fatal(e)
	}
	command := core.ResolutionCommand{Action: "confirm_result", InvocationID: tools[0].ID, Reason: "verified", Result: &core.ToolResult{ExitCode: 0}}
	if _, _, e = s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(run), "resolve", command); e == nil {
		t.Fatal("failed audit storage acknowledged")
	}
	saved, e := s.GetRun(ctx, "a", run.ID)
	if e != nil || saved.Status != "needs_attention" {
		t.Fatal("settlement escaped failed transaction", saved, e)
	}
	if claim, e := s.Claim(ctx, "other", time.Second); e != nil || claim != nil {
		t.Fatal("failed resolution unblocked queue", claim, e)
	}
	tool, e := s.GetRawToolInvocation(ctx, "a", tools[0].ID)
	if e != nil || tool.Result != nil {
		t.Fatal(tool, e)
	}
	db.Exec("DROP TRIGGER fail_resolution")
	if _, _, e = s.ResolveRun(ctx, principal("a"), run.ID, core.RunETag(run), "resolve", command); e != nil {
		t.Fatal(e)
	}
}
