package mysql

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/adapters/feishu"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func scheduleFixture(t *testing.T, store *Store, ctx context.Context) domain.Schedule {
	t.Helper()
	p := fixture(t, store, ctx)
	_, err := store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: "feishu", ID: "bot", Enabled: true,
		Data: json.RawMessage(`{"app_id":"cli_original","agent_id":"agent","secret_ref":"bot-secret"}`)}, 0)
	check(t, err)
	return domain.Schedule{Tenant: p.Tenant, AgentID: "agent", Name: "周报", Instructions: "汇总本周进展",
		Cron: "* * * * *", Timezone: "Asia/Shanghai", CreatedBy: "feishu:alice", Enabled: true,
		Delivery: &domain.DeliveryTarget{BindingID: "bot", AppID: "cli_original", RecipientType: "chat_id", RecipientID: "oc_group"}}
}

func TestScheduleDispatchSkipsMissedSlotAndKeepsOneRunPerSlot(t *testing.T) {
	store, ctx := openTestStore(t)
	draft := scheduleFixture(t, store, ctx)
	directory := application.UserService{Repository: store}
	sender, err := directory.Observe(ctx, domain.Principal{Tenant: draft.Tenant, App: "feishu:bot", User: "ou_alice"}, "feishu", "cli_original", "Alice")
	check(t, err)
	draft.CreatorUserID = sender.ProjectUserID
	schedule, err := store.SaveSchedule(ctx, draft, "creation-message")
	check(t, err)
	replay, err := store.SaveSchedule(ctx, scheduleFixtureReplay(schedule), "creation-message")
	check(t, err)
	if replay.ID != schedule.ID {
		t.Fatalf("duplicate chat plan: %s, %s", schedule.ID, replay.ID)
	}

	now, err := dbTime(ctx, store.db)
	check(t, err)
	before := now.Truncate(time.Minute).Add(-3 * time.Minute)
	err = store.WithScheduleLeadership(ctx, func(d application.ScheduleDispatcher) error {
		moveScheduleSlot(t, ctx, store, schedule, before)
		dispatchSchedule(t, ctx, d, now, true)
		firings, err := store.ScheduleFirings(ctx, schedule.Tenant, schedule.ID, 10)
		check(t, err)
		if len(firings) != 1 || firings[0].Reason != "missed_while_offline" || firings[0].RunID != "" {
			t.Fatalf("missed slot was not skipped: %+v", firings)
		}

		standbyAcquired := false
		check(t, store.WithScheduleLeadership(ctx, func(application.ScheduleDispatcher) error {
			standbyAcquired = true
			return nil
		}))
		if standbyAcquired {
			t.Fatal("standby acquired active scheduler leadership")
		}

		slot := before.Add(time.Minute)
		moveScheduleSlot(t, ctx, store, schedule, slot)
		dispatchSchedule(t, ctx, d, before, true)
		moveScheduleSlot(t, ctx, store, schedule, slot)
		dispatchSchedule(t, ctx, d, before, true)
		moveScheduleSlot(t, ctx, store, schedule, slot.Add(time.Minute))
		dispatchSchedule(t, ctx, d, before, true)
		firings, err = store.ScheduleFirings(ctx, schedule.Tenant, schedule.ID, 10)
		check(t, err)
		if len(firings) != 3 || firings[0].RunStatus != "queued" || firings[1].RunStatus != "queued" ||
			firings[0].RunID == "" || firings[1].RunID == "" || firings[0].RunID == firings[1].RunID ||
			firings[2].Reason != "missed_while_offline" {
			t.Fatalf("expected one independent run per eligible slot: %+v", firings)
		}
		run, err := store.GetRun(ctx, domain.Principal{Tenant: schedule.Tenant}, firings[1].RunID)
		check(t, err)
		if run.Origin != nil || run.User != "" || run.Schedule == nil || !run.Schedule.ScheduledAt.Equal(slot) ||
			run.Schedule.Delivery.RecipientID != "oc_group" || !strings.Contains(run.Input.Text, "Asia/Shanghai") {
			t.Fatalf("wrong scheduled run identity and snapshot: %+v", run)
		}
		next, err := store.GetRun(ctx, domain.Principal{Tenant: schedule.Tenant}, firings[0].RunID)
		check(t, err)
		if next.ConversationID == run.ConversationID || next.Schedule == nil || !next.Schedule.ScheduledAt.Equal(slot.Add(time.Minute)) {
			t.Fatal("the next slot did not create an independent conversation")
		}
		return nil
	})
	check(t, err)
}

func TestScheduleTrialKeepsHistoryAndProjectBoundaries(t *testing.T) {
	store, ctx := openTestStore(t)
	draft := scheduleFixture(t, store, ctx)
	draft.Enabled = false
	schedule, err := store.SaveSchedule(ctx, draft, "")
	check(t, err)
	_, err = store.PauseFromChat(ctx, schedule.Tenant, "feishu:bob", schedule.ID)
	expect(t, err, domain.ErrNotFound)
	_, err = store.TrialSchedule(ctx, "another-project", schedule.ID, "manual")
	expect(t, err, domain.ErrNotFound)
	trial, err := store.TrialSchedule(ctx, schedule.Tenant, schedule.ID, "manual")
	check(t, err)
	replay, err := store.TrialSchedule(ctx, schedule.Tenant, schedule.ID, "manual")
	check(t, err)
	if trial.Trigger != "manual" || trial.RunID == "" || trial.RunID != replay.RunID {
		t.Fatalf("trial idempotency broke: %+v %+v", trial, replay)
	}
	configuredAgent(t, ctx, store, schedule.Tenant, domain.Policy{})
	worker := &runtime.Worker{Store: store, Model: modelFunc(func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error) {
		return domain.ModelResponse{Text: "试运行结果"}, nil
	})}
	check(t, worker.ProcessNext(ctx, "trial-worker"))
	requireRunStatus(t, ctx, store, domain.Principal{Tenant: schedule.Tenant}, trial.RunID, "succeeded")
	firings, err := store.ScheduleFirings(ctx, schedule.Tenant, schedule.ID, 10)
	check(t, err)
	if len(firings) != 1 || firings[0].DeliveryState != "queued" {
		t.Fatalf("trial did not queue exactly one Feishu delivery: %+v", firings)
	}
	delivery, err := store.LookupDelivery(ctx, schedule.Tenant, firings[0].DeliveryID)
	check(t, err)
	if delivery.Kind != "scheduled" || delivery.Target == nil || *delivery.Target != *draft.Delivery || delivery.Text != "试运行结果" {
		t.Fatalf("trial delivery did not retain the configured destination and result: %+v", delivery)
	}
}

func TestDeleteScheduleStopsNewFiringsAndRetainsExistingRuns(t *testing.T) {
	store, ctx := openTestStore(t)
	draft := scheduleFixture(t, store, ctx)
	plan, err := store.SaveSchedule(ctx, draft, "")
	check(t, err)
	trial, err := store.TrialSchedule(ctx, plan.Tenant, plan.ID, "already-fired")
	check(t, err)
	expect(t, store.DeleteSchedule(ctx, "another-project", plan.ID, plan.Version), domain.ErrNotFound)
	expect(t, store.DeleteSchedule(ctx, plan.Tenant, plan.ID, plan.Version+1), domain.ErrConflict)
	check(t, store.DeleteSchedule(ctx, plan.Tenant, plan.ID, plan.Version))
	items, err := store.ListSchedules(ctx, plan.Tenant)
	check(t, err)
	if len(items) != 0 {
		t.Fatal("deleted schedule is still visible")
	}
	_, err = store.TrialSchedule(ctx, plan.Tenant, plan.ID, "after-delete")
	expect(t, err, domain.ErrNotFound)
	firings, err := store.ScheduleFirings(ctx, plan.Tenant, plan.ID, 10)
	check(t, err)
	if len(firings) != 1 || firings[0].RunID != trial.RunID {
		t.Fatalf("lost firing history: %+v", firings)
	}
	_, err = store.GetRun(ctx, domain.Principal{Tenant: plan.Tenant}, trial.RunID)
	check(t, err)
}

func TestSchedulesWithoutVerifiedChatCreatorAreNotActive(t *testing.T) {
	store, ctx := openTestStore(t)
	draft := scheduleFixture(t, store, ctx)
	_, err := store.SaveSchedule(ctx, draft, "missing-creator")
	expect(t, err, domain.ErrInvalid)
	plan, err := store.SaveSchedule(ctx, draft, "")
	check(t, err)
	_, err = store.db.ExecContext(ctx, "UPDATE schedules SET source_key=?, next_fire_at=UTC_TIMESTAMP(6) WHERE tenant_id=? AND id=?",
		requestKeyDigest("unverified-chat"), plan.Tenant, plan.ID)
	check(t, err)
	rows, err := store.ListSchedules(ctx, plan.Tenant)
	check(t, err)
	if len(rows) != 0 {
		t.Fatal("plan without a verified creator is still visible")
	}
	_, err = store.TrialSchedule(ctx, plan.Tenant, plan.ID, "unverified-trial")
	expect(t, err, domain.ErrNotFound)
	check(t, store.WithScheduleLeadership(ctx, func(d application.ScheduleDispatcher) error {
		dispatchSchedule(t, ctx, d, time.Time{}, false)
		return nil
	}))
}

func TestRunningFiringDoesNotBlockNextScheduleRun(t *testing.T) {
	store, ctx := openTestStore(t)
	plan, err := store.SaveSchedule(ctx, scheduleFixture(t, store, ctx), "")
	check(t, err)
	first, err := store.TrialSchedule(ctx, plan.Tenant, plan.ID, "first")
	check(t, err)
	_, run := claim(t, store, ctx, "worker", domain.Run{ID: first.RunID})
	next, err := store.TrialSchedule(ctx, plan.Tenant, plan.ID, "next")
	check(t, err)
	_, nextRun := claim(t, store, ctx, "another-worker", domain.Run{ID: next.RunID})
	if nextRun.ConversationID == run.ConversationID {
		t.Fatal("new firing reused the active conversation")
	}
	requireRunStatus(t, ctx, store, domain.Principal{Tenant: plan.Tenant}, first.RunID, "running")
}

func TestScheduleFailsWithoutReplayingUncertainTool(t *testing.T) {
	for _, tc := range []struct {
		name                string
		interrupted, notify bool
	}{
		{"trial tool returns unknown", false, true},
		{"automatic firing interrupted", true, true},
		{"failure notifications disabled", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, ctx := openTestStore(t)
			draft := scheduleFixture(t, store, ctx)
			draft.Delivery.NotifyOnFailure = tc.notify
			configuredAgent(t, ctx, store, draft.Tenant, domain.Policy{})
			plan, err := store.SaveSchedule(ctx, draft, "")
			check(t, err)
			if tc.interrupted {
				now, err := dbTime(ctx, store.db)
				check(t, err)
				slot := now.Truncate(time.Minute)
				moveScheduleSlot(t, ctx, store, plan, slot)
				check(t, store.WithScheduleLeadership(ctx, func(d application.ScheduleDispatcher) error {
					dispatchSchedule(t, ctx, d, slot, true)
					return nil
				}))
			} else {
				_, err := store.TrialSchedule(ctx, plan.Tenant, plan.ID, "unknown-tool")
				check(t, err)
			}
			firings, err := store.ScheduleFirings(ctx, plan.Tenant, plan.ID, 10)
			check(t, err)
			if len(firings) != 1 || firings[0].RunID == "" {
				t.Fatalf("missing scheduled run: %+v", firings)
			}
			runID := firings[0].RunID
			p := domain.Principal{Tenant: plan.Tenant}
			first := domain.ToolCall{ID: "uncertain", Name: "file_read", Arguments: json.RawMessage(`{"path":"first.txt"}`)}
			second := domain.ToolCall{ID: "unstarted", Name: "file_read", Arguments: json.RawMessage(`{"path":"second.txt"}`)}
			modelCalls, executions, inspections := 0, 0, 0
			worker := &runtime.Worker{Store: store, Model: modelFunc(func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error) {
				modelCalls++
				return domain.ModelResponse{Calls: []domain.ToolCall{first, second}}, nil
			})}
			worker.Local = testExecutor{execute: func(_ context.Context, in domain.Invocation) domain.ToolResult {
				executions++
				if tc.interrupted || in.Call.ID != first.ID {
					t.Errorf("unexpected tool execution: %s", in.Call.ID)
				}
				return domain.ToolResult{State: "unknown", Text: "uncertain execution evidence"}
			}, inspect: func(_ context.Context, in domain.Invocation) (domain.ToolResult, bool) {
				inspections++
				if in.Call.ID != first.ID {
					t.Errorf("unexpected inspected call: %s", in.Call.ID)
				}
				return domain.ToolResult{}, false
			}}
			if tc.interrupted {
				lease, run := claim(t, store, ctx, "stopped-worker", domain.Run{ID: runID})
				first.State, first.Definition = "executing", domain.ToolDefinition{Name: "file_read", Kind: "file_read"}
				second.State = "pending"
				run.Tools = []domain.ToolCall{first, second}
				_, err = store.Step(ctx, lease, run, nil, nil, nil)
				check(t, err)
				expireAcceptanceLease(t, ctx, store, domain.Conversation{Tenant: plan.Tenant, ID: run.ConversationID})
			}
			check(t, worker.ProcessNext(ctx, "schedule-worker"))
			result := requireRunStatus(t, ctx, store, p, runID, "failed")
			if result.ErrorCode != "TOOL_RESULT_UNKNOWN" || result.EndedAt == nil || result.PausedAt != nil || len(result.Tools) != 2 ||
				result.Tools[0].State != "unknown" || result.Tools[0].Result == "" || result.Tools[1].State != "skipped" {
				t.Fatalf("unknown tool did not close the run with its evidence: %+v", result)
			}
			if tc.interrupted && (modelCalls != 0 || executions != 0 || inspections != 1) ||
				!tc.interrupted && (modelCalls != 1 || executions != 1 || inspections != 0) {
				t.Fatalf("unexpected replay or continuation: models=%d execute=%d inspect=%d", modelCalls, executions, inspections)
			}
			_, _, err = store.Claim(ctx, "another-worker", time.Minute)
			expect(t, err, domain.ErrNotFound)
			firings, err = store.ScheduleFirings(ctx, plan.Tenant, plan.ID, 10)
			check(t, err)
			if !tc.notify {
				if firings[0].DeliveryID != "" {
					t.Fatalf("disabled failure notification was queued: %+v", firings[0])
				}
				return
			}
			delivery, err := store.LookupDelivery(ctx, plan.Tenant, firings[0].DeliveryID)
			check(t, err)
			if delivery.State != "queued" || delivery.Target == nil || *delivery.Target != *draft.Delivery || !strings.Contains(delivery.Text, "工具结果无法确认") {
				t.Fatalf("incorrect failure notification: %+v", delivery)
			}
		})
	}
}

func TestFeishuConversationSchedulesFutureResultThroughRealQueue(t *testing.T) {
	store, ctx := openTestStore(t)
	draft := scheduleFixture(t, store, ctx)
	configuredAgent(t, ctx, store, draft.Tenant, domain.Policy{})
	bot := feishu.New(store, nil, nil)
	service := &application.ScheduleService{Repository: store}
	event := application.Inbox{Tenant: draft.Tenant, BindingID: "bot", MessageID: "om_create", ChatID: "group:oc_group",
		Sender: "ou_group_member", Kind: "text", Text: "每天九点在本群发周报", Payload: `{"app_id":"cli_original"}`}
	_, err := store.PutInbox(ctx, event)
	check(t, err)
	conversation, err := store.ChannelConversation(ctx, event, "agent", false)
	check(t, err)
	directory := application.UserService{Repository: store}
	sender, err := directory.Observe(ctx, domain.Principal{Tenant: draft.Tenant, App: "feishu:bot", User: event.Sender},
		"feishu", "cli_original", "原创建人")
	check(t, err)
	chatRun, err := store.Submit(ctx, sender, conversation.ID, domain.Input{Text: event.Text}, "chat", "create-from-group",
		&domain.Origin{BindingID: "bot", MessageID: event.MessageID, ChatID: event.ChatID})
	check(t, err)

	modelCalls := 0
	worker := &runtime.Worker{Store: store, ScheduleTools: bot.ScheduleTools(service),
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			modelCalls++
			available := false
			for _, tool := range req.Tools {
				available = available || tool.Name == "schedule_create"
			}
			if modelCalls == 1 {
				if !available {
					t.Error("verified ordinary group member did not receive the create tool")
				}
				return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "call_schedule", Name: "schedule_create",
					Arguments: json.RawMessage(`{"name":"周报","instructions":"汇总周报","cron":"0 9 * * *","timezone":"Asia/Shanghai"}`)}}}, nil
			}
			if available {
				t.Error("scheduled run unexpectedly received the chat create tool")
			}
			return domain.ModelResponse{Text: "今日周报"}, nil
		}),
	}
	check(t, worker.ProcessNext(ctx, "chat-controller"))
	confirmation := requireRunStatus(t, ctx, store, sender, chatRun.ID, "succeeded")
	plans, err := store.ListSchedules(ctx, draft.Tenant)
	check(t, err)
	if len(plans) != 1 || !plans[0].Enabled || plans[0].Delivery == nil || plans[0].Delivery.RecipientID != "oc_group" ||
		!strings.Contains(confirmation.Result.Text, plans[0].ID) || modelCalls != 1 {
		t.Fatalf("wrong chat creation or confirmation: %+v %+v", plans, confirmation.Result)
	}
	plan := plans[0]
	if plan.CreatorUserID != sender.ProjectUserID {
		t.Fatal("the plan did not store the verified creator")
	}
	replyQueued, err := store.ListDeliveries(ctx, draft.Tenant, 20)
	check(t, err)
	var hasReply bool
	for _, reply := range replyQueued {
		hasReply = hasReply || reply.Kind == "final" && reply.MessageID == event.MessageID && strings.Contains(reply.Text, plan.ID)
	}
	if !hasReply {
		t.Fatal("confirmation reply to the original message was not queued")
	}

	now, err := dbTime(ctx, store.db)
	check(t, err)
	fireAt := now.Truncate(time.Minute)
	moveScheduleSlot(t, ctx, store, plan, fireAt)
	check(t, store.WithScheduleLeadership(ctx, func(d application.ScheduleDispatcher) error {
		dispatchSchedule(t, ctx, d, fireAt, true)
		return nil
	}))
	check(t, worker.ProcessNext(ctx, "schedule-controller"))
	fires, err := store.ScheduleFirings(ctx, draft.Tenant, plan.ID, 10)
	check(t, err)
	if len(fires) != 1 || fires[0].RunStatus != "succeeded" || fires[0].DeliveryState != "queued" || modelCalls != 2 {
		t.Fatalf("scheduled result was not queued for proactive delivery: %+v calls=%d", fires, modelCalls)
	}
	delivery, err := store.LookupDelivery(ctx, draft.Tenant, fires[0].DeliveryID)
	check(t, err)
	if delivery.Target == nil || delivery.Target.RecipientID != "oc_group" || delivery.Text != "今日周报" || delivery.Kind != "scheduled" {
		t.Fatalf("wrong scheduled notification: %+v", delivery)
	}
}

func TestScheduledDeliveryUsesSavedArtifactsAndDistinguishesInterruptedSend(t *testing.T) {
	store, ctx := openTestStore(t)
	draft := scheduleFixture(t, store, ctx)
	plan, err := store.SaveSchedule(ctx, draft, "")
	check(t, err)
	now, err := dbTime(ctx, store.db)
	check(t, err)
	slot := now.Truncate(time.Minute)
	moveScheduleSlot(t, ctx, store, plan, slot)
	err = store.WithScheduleLeadership(ctx, func(d application.ScheduleDispatcher) error {
		dispatchSchedule(t, ctx, d, slot, true)
		return nil
	})
	check(t, err)
	firings, err := store.ScheduleFirings(ctx, plan.Tenant, plan.ID, 10)
	check(t, err)
	if len(firings) != 1 || firings[0].RunID == "" {
		t.Fatalf("missing scheduled run: %+v", firings)
	}
	run := domain.Run{ID: firings[0].RunID}
	lease, running := claim(t, store, ctx, "scheduled-card", run)
	running.Status = "succeeded"
	running.Result = &domain.Message{Role: "assistant", Text: "**周报**已生成"}
	running.Files = []domain.File{{ID: "image", Name: "report.png", MIME: "image/png", Kind: "artifact", Size: 100},
		{ID: "input", Kind: "input"}}
	_, err = store.Step(ctx, lease, running, []domain.Message{*running.Result}, nil, nil)
	check(t, err)
	firings, err = store.ScheduleFirings(ctx, plan.Tenant, plan.ID, 10)
	check(t, err)
	d, err := store.LookupDelivery(ctx, plan.Tenant, firings[0].DeliveryID)
	check(t, err)
	if d.Kind != "scheduled" || d.Target == nil || d.Target.RecipientID != "oc_group" || len(d.Artifacts) != 1 ||
		d.ConversationID != running.ConversationID || d.Text != "**周报**已生成" {
		t.Fatalf("wrong captured delivery: %+v", d)
	}
	attempt, err := store.BeginDelivery(ctx, d.ID)
	check(t, err)
	check(t, store.CompleteDelivery(ctx, d.ID, attempt, "unknown", "preparing was interrupted"))
	d, err = store.LookupDelivery(ctx, plan.Tenant, d.ID)
	check(t, err)
	if d.State != "queued" {
		t.Fatalf("preparation interruption should retry: %+v", d)
	}
	_, err = store.db.ExecContext(ctx, `UPDATE deliveries SET next_attempt_at=UTC_TIMESTAMP(6) WHERE id=?`, d.ID)
	check(t, err)
	attempt, err = store.BeginDelivery(ctx, d.ID)
	check(t, err)
	// A binding changed after the adapter read it during preparation.
	_, err = store.PutResource(ctx, domain.Resource{Tenant: plan.Tenant, Kind: "feishu", ID: "bot", Enabled: true,
		Data: json.RawMessage(`{"app_id":"cli_replacement","agent_id":"agent"}`)}, 1)
	check(t, err)
	expect(t, store.AuthorizeScheduledDelivery(ctx, d.ID, attempt), domain.ErrConflict)
	_, err = store.PutResource(ctx, domain.Resource{Tenant: plan.Tenant, Kind: "feishu", ID: "bot", Enabled: true,
		Data: json.RawMessage(`{"app_id":"cli_original","agent_id":"agent"}`)}, 2)
	check(t, err)
	check(t, store.AuthorizeScheduledDelivery(ctx, d.ID, attempt))
	check(t, store.CompleteDelivery(ctx, d.ID, attempt, "unknown", "POST result unknown"))
	d, err = store.LookupDelivery(ctx, plan.Tenant, d.ID)
	check(t, err)
	if d.State != "unknown" {
		t.Fatalf("authorized interruption should be held for inspection: %+v", d)
	}
	expect(t, store.RetryDelivery(ctx, plan.Tenant, d.ID), domain.ErrConflict)
}

func scheduleFixtureReplay(s domain.Schedule) domain.Schedule {
	s.ID, s.Version = "", 0
	return s
}

func moveScheduleSlot(t *testing.T, ctx context.Context, store *Store, s domain.Schedule, at time.Time) {
	t.Helper()
	_, err := store.db.ExecContext(ctx, `UPDATE schedules SET next_fire_at=? WHERE tenant_id=? AND id=?`, at, s.Tenant, s.ID)
	check(t, err)
}

func dispatchSchedule(t *testing.T, ctx context.Context, d application.ScheduleDispatcher, cutoff time.Time, want bool) {
	t.Helper()
	found, err := d.DispatchSchedule(ctx, cutoff)
	check(t, err)
	if found != want {
		t.Fatalf("dispatch returned %t, want %t", found, want)
	}
}
