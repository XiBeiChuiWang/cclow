package feishu

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestScheduleCreateUsesVerifiedFeishuDestination(t *testing.T) {
	for _, tc := range []struct{ chat, recipientType, recipientID, reply string }{
		{"p2p:oc_p2p", "open_id", "ou_requester", "当前飞书私聊"},
		{"group:oc_group", "chat_id", "oc_group", "当前飞书群"},
		{"group:oc_group:thread:omt_topic", "chat_id", "oc_group", "当前飞书群"},
	} {
		t.Run(tc.chat, func(t *testing.T) {
			manager, service, run := scheduleChatFixture(tc.chat)
			executor := manager.ScheduleTools(service)
			call := scheduleInvocation(run, "schedule_create", `{"name":"每日报告","instructions":"汇总发版记录，附原始链接","cron":"30 9 * * *"}`)
			result := executor.Execute(context.Background(), call)
			if result.State != "succeeded" {
				t.Fatalf("create = %+v", result)
			}
			saved := service.saved
			if saved.AgentID != "agent" || saved.Tenant != "project" || saved.CreatedBy == "" || !saved.Enabled ||
				saved.Name != "每日报告" || saved.Instructions != "汇总发版记录，附原始链接" || saved.Cron != "30 9 * * *" || saved.Timezone != "Asia/Shanghai" ||
				saved.Delivery == nil || saved.Delivery.BindingID != "bot" || saved.Delivery.AppID != "cli_original" ||
				saved.Delivery.RecipientType != tc.recipientType || saved.Delivery.RecipientID != tc.recipientID || saved.Delivery.NotifyOnFailure {
				t.Fatalf("persisted schedule = %+v, target = %+v", saved, saved.Delivery)
			}
			for _, text := range []string{"sch_saved", "2026-12-08 09:30", "Asia/Shanghai", tc.reply} {
				if !strings.Contains(result.Text, text) {
					t.Errorf("confirmation %q is missing %q", result.Text, text)
				}
			}
			call.Call.ID = "retry_tool_call"
			call.Run.ID = "retry_run"
			if recovered, ok := executor.Inspect(context.Background(), call); !ok || recovered.State != result.State || recovered.Text != result.Text {
				t.Fatalf("create recovery = %+v, %v", recovered, ok)
			}
		})
	}
}

func TestScheduleToolsRejectUnverifiedSourceAndArguments(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Manager, *domain.Invocation)
	}{
		{"wrong chat", func(_ *Manager, in *domain.Invocation) { in.Run.Origin.ChatID = "p2p:oc_other" }},
		{"no receipt", func(_ *Manager, in *domain.Invocation) { in.Run.Origin.MessageID = "om_unknown" }},
		{"changed app", func(m *Manager, _ *domain.Invocation) {
			store := m.store.(*scheduleChatStore)
			store.bindings[0] = botResource("bot", "cli_replaced")
		}},
		{"disabled bot", func(m *Manager, _ *domain.Invocation) { m.store.(*scheduleChatStore).bindings[0].Enabled = false }},
		{"no origin", func(_ *Manager, in *domain.Invocation) { in.Run.Origin = nil }},
		{"compaction", func(_ *Manager, in *domain.Invocation) { in.Run.Kind = "compaction" }},
		{"supplied recipient", func(_ *Manager, in *domain.Invocation) {
			in.Call.Arguments = json.RawMessage(`{"name":"日报","instructions":"查进度","cron":"0 9 * * *","recipient_id":"oc_other"}`)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manager, service, run := scheduleChatFixture("p2p:oc_p2p")
			in := scheduleInvocation(run, "schedule_create", `{"name":"日报","instructions":"查进度","cron":"0 9 * * *"}`)
			tc.change(manager, &in)
			if result := manager.ScheduleTools(service).Execute(context.Background(), in); result.State != "failed" || service.saved.ID != "" {
				t.Fatalf("unverified source created a schedule: %+v, %+v", result, service.saved)
			}
		})
	}
}

func TestSchedulePauseScopesOwnerToSenderAndTopic(t *testing.T) {
	ctx := context.Background()
	manager, service, run := scheduleChatFixture("group:oc_group:thread:omt_topic")
	in := scheduleInvocation(run, "schedule_create", `{"name":"日报","instructions":"查进度","cron":"0 9 * * *"}`)
	if result := manager.ScheduleTools(service).Execute(ctx, in); result.State != "succeeded" {
		t.Fatalf("create = %+v", result)
	}
	owner := service.saved.CreatedBy
	legitimate := scheduleInvocation(run, "schedule_pause", `{"id_or_name":"日报"}`)
	otherSender := legitimate
	otherSender.Run.User = "ou_other"
	if result := manager.ScheduleTools(service).Execute(ctx, otherSender); result.State != "failed" || !service.saved.Enabled {
		t.Fatalf("another sender paused schedule: %+v", result)
	}
	otherTopic := legitimate
	otherTopic.Run.Origin = &domain.Origin{BindingID: "bot", ChatID: "group:oc_group:thread:omt_other", MessageID: "om_other"}
	manager.store.(*scheduleChatStore).chats["om_other"] = otherTopic.Run.Origin.ChatID
	if result := manager.ScheduleTools(service).Execute(ctx, otherTopic); result.State != "failed" || !service.saved.Enabled {
		t.Fatalf("another topic paused schedule: %+v", result)
	}
	if result := manager.ScheduleTools(service).Execute(ctx, legitimate); result.State != "succeeded" || service.saved.Enabled || service.saved.CreatedBy != owner || !strings.Contains(result.Text, "sch_saved") {
		t.Fatalf("pause = %+v, schedule = %+v", result, service.saved)
	}
}

func scheduleInvocation(run domain.Run, tool, input string) domain.Invocation {
	return domain.Invocation{Run: run, Call: domain.ToolCall{
		ID: "tool_call", Name: tool, Definition: domain.ToolDefinition{Kind: tool}, Arguments: json.RawMessage(input),
	}}
}

type scheduleChatStore struct {
	fixtureStore
	chats map[string]string
}

func (s *scheduleChatStore) DeliverySource(_ context.Context, tenant, binding, message string) (string, string, error) {
	chat := s.chats[message]
	if tenant != "project" || binding != "bot" || chat == "" {
		return "", "", domain.ErrNotFound
	}
	return chat, `{"app_id":"cli_original","binding_version":2}`, nil
}

type chatScheduleServiceFixture struct {
	saved domain.Schedule
	key   string
}

func (s *chatScheduleServiceFixture) CreateFromChat(_ context.Context, plan domain.Schedule, key string) (domain.Schedule, error) {
	if s.key == key && s.saved.ID != "" {
		return s.saved, nil
	}
	plan.ID = "sch_saved"
	next := time.Date(2026, 12, 8, 1, 30, 0, 0, time.UTC)
	plan.NextFireAt = &next
	s.saved, s.key = plan, key
	return s.saved, nil
}

func (s *chatScheduleServiceFixture) FindChatCreation(_ context.Context, tenant, key string) (domain.Schedule, error) {
	if tenant != s.saved.Tenant || key == "" || s.key != key {
		return domain.Schedule{}, domain.ErrNotFound
	}
	return s.saved, nil
}

func (s *chatScheduleServiceFixture) PauseFromChat(_ context.Context, tenant, owner, idOrName string) (domain.Schedule, error) {
	if tenant != s.saved.Tenant || owner != s.saved.CreatedBy || idOrName != s.saved.ID && idOrName != s.saved.Name {
		return domain.Schedule{}, domain.ErrNotFound
	}
	s.saved.Enabled = false
	s.saved.NextFireAt = nil
	return s.saved, nil
}

func scheduleChatFixture(chat string) (*Manager, *chatScheduleServiceFixture, domain.Run) {
	store := &scheduleChatStore{
		fixtureStore: fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_original")}},
		chats:        map[string]string{"om_request": chat},
	}
	return New(store, nil, nil), &chatScheduleServiceFixture{}, domain.Run{
		ID: "run_chat", Tenant: "project", AgentID: "agent", App: "feishu:bot", User: "ou_requester", ProjectUserID: "user_requester", Kind: "chat",
		Origin: &domain.Origin{BindingID: "bot", MessageID: "om_request", ChatID: chat},
	}
}
