package mysql

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func TestThresholdCompactionKeepsRecentWholeTurns(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	conv := create(t, store, ctx, p, "threshold-compaction")
	first := submit(t, store, ctx, p, conv, "first", "previous agreement "+strings.Repeat("x", 3100))
	second := submit(t, store, ctx, p, conv, "second", "recent agreement")
	worker := &runtime.Worker{Store: store, Model: modelFunc(func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error) {
		return domain.ModelResponse{Text: "settled"}, nil
	})}
	check(t, worker.ProcessNext(ctx, "first-history"))
	check(t, worker.ProcessNext(ctx, "second-history"))
	requireRunStatus(t, ctx, store, p, first.ID, "succeeded")
	requireRunStatus(t, ctx, store, p, second.ID, "succeeded")

	var config domain.Agent
	check(t, json.Unmarshal(agent.Data, &config))
	config.Policy = domain.Policy{MaxContext: 3800, MaxOutput: 256, CompactAtPercent: 50}
	agent.Data = storeJSON(t, config)
	_, err := store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	current := submit(t, store, ctx, p, conv, "current", "current question")
	types := make([]string, 0, 2)
	worker.Model = modelFunc(func(_ context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		if strings.HasPrefix(request.Prompt, "Summarize ") {
			types = append(types, "summary")
			if len(request.Messages) != 1 || !strings.Contains(request.Messages[0].Text, "previous agreement") ||
				strings.Contains(request.Messages[0].Text, "recent agreement") {
				t.Errorf("summary did not cover exactly earlier history")
			}
			return domain.ModelResponse{Text: "saved earlier decision"}, nil
		}
		types = append(types, "main")
		if !strings.Contains(request.Prompt, "saved earlier decision") || len(request.Messages) != 3 ||
			request.Messages[0].Text != "recent agreement" || request.Messages[2].Text != "current question" {
			t.Errorf("main model did not receive the saved summary and whole recent turns")
		}
		return domain.ModelResponse{Text: "result using summary"}, nil
	})
	check(t, worker.ProcessNext(ctx, "threshold-worker"))
	run := requireRunStatus(t, ctx, store, p, current.ID, "succeeded")
	raw, summary, err := store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if strings.Join(types, " ") != "summary main" || run.Compactions != 1 || summary.Text != "saved earlier decision" ||
		len(raw) != 6 || summary.Through != raw[1].Seq {
		t.Fatalf("threshold compaction state: calls=%v compactions=%d summary=%+v messages=%d", types, run.Compactions, summary, len(raw))
	}
}

type stopAfterSummaryCommit struct {
	application.Store
	stop context.CancelFunc
}

func (s stopAfterSummaryCommit) Step(ctx context.Context, lease domain.Lease, run domain.Run, messages []domain.Message, events []domain.Event, summary *domain.Summary) (domain.Run, error) {
	next, err := s.Store.Step(ctx, lease, run, messages, events, summary)
	if err == nil && summary != nil {
		s.stop()
	}
	return next, err
}

func manualCompactionFixture(t *testing.T, ctx context.Context, store *Store, p domain.Principal, compactions int) domain.Conversation {
	t.Helper()
	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{MaxOutput: 256, MaxCompactions: compactions})
	model, err := store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: "model", ID: "narrow-summary",
		Enabled: true, Data: storeJSON(t, domain.ModelConfig{Provider: "demo", Model: "narrow-summary", ContextWindow: 1500})}, 0)
	check(t, err)
	var config domain.Agent
	check(t, json.Unmarshal(agent.Data, &config))
	config.SummaryModel = &domain.Ref{ID: model.ID}
	agent.Data = storeJSON(t, config)
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	conv := create(t, store, ctx, p, "manual-recovery")
	worker := &runtime.Worker{Store: store, Model: modelFunc(func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error) {
		return domain.ModelResponse{Text: "settled"}, nil
	})}
	for _, topic := range []string{"topic-a", "topic-b", "topic-c", "topic-d"} {
		run := submit(t, store, ctx, p, conv, topic, topic+strings.Repeat("x", 530))
		check(t, worker.ProcessNext(ctx, "manual-history"))
		requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	}
	return conv
}

func expireAcceptanceLease(t *testing.T, ctx context.Context, store *Store, conv domain.Conversation) {
	t.Helper()
	_, err := store.db.ExecContext(ctx, "UPDATE conversations SET lease_expires_at=UTC_TIMESTAMP(6) WHERE tenant_id=? AND id=?", conv.Tenant, conv.ID)
	check(t, err)
}

func TestManualCompactionReusesCommittedSummaryAfterStop(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conv := manualCompactionFixture(t, ctx, store, p, 2)
	run, err := store.Submit(ctx, p, conv.ID, domain.Input{Text: "retain requirements"}, "compaction", "manual", nil)
	check(t, err)
	stoppedCtx, stop := context.WithCancel(ctx)
	defer stop()
	calls := 0
	model := modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		calls++
		if req.Config.Model != "narrow-summary" || !strings.Contains(req.Prompt, "retain requirements") {
			t.Errorf("manual summary missed selected model or user focus")
		}
		return domain.ModelResponse{Text: "kept original summary"}, nil
	})
	worker := &runtime.Worker{Store: stopAfterSummaryCommit{Store: store, stop: stop}, Model: model}
	expect(t, worker.ProcessNext(stoppedCtx, "manual-before-stop"), context.Canceled)
	atCheckpoint := requireRunStatus(t, ctx, store, p, run.ID, "running")
	history, persisted, err := store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if len(history) != 8 || atCheckpoint.Compactions != 1 || persisted.Text != "kept original summary" || persisted.Through != history[1].Seq {
		t.Fatalf("first checkpoint did not cover only the first complete turn: %+v", persisted)
	}
	expireAcceptanceLease(t, ctx, store, conv)
	reopened, err := Open(ctx, os.Getenv("AGENT_MYSQL_TEST_DSN"))
	check(t, err)
	defer reopened.Close()
	worker.Store = reopened
	check(t, worker.ProcessNext(ctx, "manual-after-stop"))
	settled := requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	_, final, err := reopened.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if calls != 1 || settled.Compactions != 1 || len(settled.Attempts) != 1 || final != persisted {
		t.Fatalf("resumed operation repeated committed compaction: calls=%d compactions=%d summary=%+v", calls, settled.Compactions, final)
	}
}

func TestInterruptedManualCompactionRespectsAttemptBudget(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conv := manualCompactionFixture(t, ctx, store, p, 1)
	run, err := store.Submit(ctx, p, conv.ID, domain.Input{}, "compaction", "manual", nil)
	check(t, err)
	stoppedCtx, stop := context.WithCancel(ctx)
	defer stop()
	calls := 0
	worker := &runtime.Worker{Store: store, Model: modelFunc(func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error) {
		calls++
		stop()
		return domain.ModelResponse{}, context.Canceled
	})}
	expect(t, worker.ProcessNext(stoppedCtx, "manual-interrupted"), context.Canceled)
	expireAcceptanceLease(t, ctx, store, conv)
	worker.Model = modelFunc(func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error) {
		calls++
		return domain.ModelResponse{Text: "must not consume another attempt"}, nil
	})
	check(t, worker.ProcessNext(ctx, "manual-new-worker"))
	finished := requireRunStatus(t, ctx, store, p, run.ID, "failed")
	_, summary, err := store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if calls != 1 || finished.ErrorCode != "COMPACTION_LIMIT_EXCEEDED" || finished.Compactions != 0 ||
		len(finished.Attempts) != 1 || finished.Attempts[0].State != "interrupted" || summary.Through != 0 {
		t.Fatalf("interruption re-opened compaction budget: calls=%d run=%+v summary=%+v", calls, finished, summary)
	}
}

func TestInterruptedToolUnknownThenConfirmedResumesOnlyOriginalRun(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	conv := create(t, store, ctx, p, "unknown-after-crash")
	first := submit(t, store, ctx, p, conv, "first", "first request")
	second := submit(t, store, ctx, p, conv, "second", "second request")
	other := submit(t, store, ctx, p, create(t, store, ctx, p, "independent"), "other", "independent request")
	executions, inspections := 0, 0
	stoppedCtx, stop := context.WithCancel(ctx)
	defer stop()
	worker := &runtime.Worker{Store: store, Model: modelFunc(func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error) {
		return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "uncertain-effect", Name: "file_read", Arguments: json.RawMessage(`{"path":"test.txt"}`)}}}, nil
	}), Local: testExecutor{execute: func(_ context.Context, in domain.Invocation) domain.ToolResult {
		if in.Call.State != "executing" {
			t.Errorf("tool ran before start permit was saved")
		}
		executions++
		stop()
		return domain.ToolResult{State: "succeeded", Text: "effect happened before stop"}
	}}}
	expect(t, worker.ProcessNext(stoppedCtx, "before-stop"), context.Canceled)
	before := requireRunStatus(t, ctx, store, p, first.ID, "running")
	if len(before.Tools) != 1 || before.Tools[0].State != "executing" || before.UserMessageID == "" {
		t.Fatalf("interrupted start was not durable: %+v", before)
	}
	expireAcceptanceLease(t, ctx, store, conv)
	reopened, err := Open(ctx, os.Getenv("AGENT_MYSQL_TEST_DSN"))
	check(t, err)
	defer reopened.Close()
	worker.Store = reopened
	worker.Local = testExecutor{
		execute: func(context.Context, domain.Invocation) domain.ToolResult {
			t.Error("recovering tool execution fired twice")
			return domain.ToolResult{}
		},
		inspect: func(_ context.Context, in domain.Invocation) (domain.ToolResult, bool) {
			inspections++
			if in.Call.ID != "uncertain-effect" {
				t.Error("recovery inspected a different invocation")
			}
			return domain.ToolResult{}, false
		},
	}
	worker.Model = modelFunc(func(_ context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		for _, msg := range request.Messages {
			if msg.Text == "first request" {
				t.Error("paused conversation reached model before confirmation")
			}
		}
		return domain.ModelResponse{Text: "independent finished"}, nil
	})
	check(t, worker.ProcessNext(ctx, "after-stop"))
	paused := requireRunStatus(t, ctx, reopened, p, first.ID, "needs_attention")
	if paused.Tools[0].State != "unknown" || paused.UserMessageID != before.UserMessageID {
		t.Fatalf("recovery lost tool state or repeated user input: %+v", paused)
	}
	check(t, worker.ProcessNext(ctx, "independent-worker"))
	requireRunStatus(t, ctx, reopened, p, other.ID, "succeeded")
	requireRunStatus(t, ctx, reopened, p, second.ID, "queued")
	_, _, err = reopened.Claim(ctx, "paused-queue", time.Minute)
	expect(t, err, domain.ErrNotFound)
	resolution := domain.Resolution{Outcome: "succeeded", Reason: "verified separately by administrator", Result: "confirmed effect", Actor: "admin"}
	_, err = reopened.Resolve(ctx, p.Tenant, first.ID, "uncertain-effect", resolution)
	check(t, err)
	worker.Model = modelFunc(func(_ context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		last := request.Messages[len(request.Messages)-1]
		if last.Text != resolution.Result || last.Role != "tool" || last.ToolID != "uncertain-effect" {
			t.Errorf("model did not receive confirmed original result: %+v", last)
		}
		return domain.ModelResponse{Text: "first finished"}, nil
	})
	check(t, worker.ProcessNext(ctx, "after-resolution"))
	requireRunStatus(t, ctx, reopened, p, first.ID, "succeeded")
	worker.Model = modelFunc(func(_ context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		if last := request.Messages[len(request.Messages)-1]; last.Text != "second request" {
			t.Errorf("queued request started out of order: %+v", last)
		}
		return domain.ModelResponse{Text: "second finished"}, nil
	})
	check(t, worker.ProcessNext(ctx, "next-in-queue"))
	requireRunStatus(t, ctx, reopened, p, second.ID, "succeeded")
	if executions != 1 || inspections != 1 {
		t.Fatalf("recovery did not reuse the original attempt: executions=%d inspections=%d", executions, inspections)
	}
}
