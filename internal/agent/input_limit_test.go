package agent_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/agent"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"testing"
	"time"
)

type inputLimitStore struct {
	*storemysql.Store
	bad string
}

func (s inputLimitStore) InputFilesForRun(ctx context.Context, l core.Lease) ([]core.InputFileRef, error) {
	if l.RunID == s.bad {
		return nil, core.Conflict("FILE_REFERENCE_LIMIT", "legacy queued inputs exceed limit")
	}
	return s.Store.InputFilesForRun(ctx, l)
}
func TestDeterministicInputLimitFailureUnblocksQueue(t *testing.T) {
	s := store(t)
	first := input(t, s, "a", "", "bad files")
	second := input(t, s, "a", first.ConversationID, "next")
	claim, e := s.Claim(t.Context(), "old", 40*time.Millisecond)
	if e != nil || claim == nil {
		t.Fatal(e)
	}
	if _, e = s.Admit(t.Context(), claim.Lease); e != nil {
		t.Fatal(e)
	}
	defs := []core.ToolDefinition{{Name: "shell", Parameters: []byte(`{"type":"object"}`)}}
	attempt, e := s.StartAttempt(t.Context(), claim.Lease, core.ModelRequest{Tools: defs})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitToolBatch(t.Context(), claim.Lease, attempt, core.ModelResponse{ToolCalls: []core.ToolCall{{ID: "pending", Name: "shell", Arguments: `{"command":"must-not-run"}`}}, FinishReason: "tool_calls"}, defs); e != nil {
		t.Fatal(e)
	}
	r := agent.New(inputLimitStore{s, first.ID}, providerFunc(func(context.Context, core.ModelRequest, func(core.Delta)) (core.ModelResponse, error) {
		return core.ModelResponse{Text: "OK", FinishReason: "stop"}, nil
	}), agent.Options{MaxActive: 2, PollInterval: 5 * time.Millisecond, LeaseDuration: 50 * time.Millisecond})
	r.Start(t.Context())
	defer r.Close(context.Background())
	saved := wait(t, s, first, "failed")
	if saved.Error == nil || saved.Error.Code != "FILE_REFERENCE_LIMIT" {
		t.Fatal(saved)
	}
	wait(t, s, second, "succeeded")
	messages, e := s.Messages(t.Context(), "a", first.ConversationID, 0, 100)
	if e != nil {
		t.Fatal(e)
	}
	paired := false
	for _, m := range messages {
		if m.Role == "tool" && m.ToolCallID == "pending" {
			paired = true
		}
	}
	if !paired {
		t.Fatal("pending assistant call was orphaned")
	}
}
