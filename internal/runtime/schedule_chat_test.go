package runtime

import (
	"context"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestScheduleToolsOnlyInFeishuChatRuns(t *testing.T) {
	executor := scheduleExecutorFixture{}
	worker := &Worker{ScheduleTools: executor}
	feishu := domain.Run{
		App: "feishu:bot", User: "ou_sender", Kind: "chat",
		Origin: &domain.Origin{BindingID: "bot", MessageID: "om_request", ChatID: "group:oc_chat"},
	}
	for _, tc := range []struct {
		name   string
		change func(*domain.Run)
		want   bool
	}{
		{"Feishu chat", func(*domain.Run) {}, true},
		{"API app", func(r *domain.Run) { r.App = "app" }, false},
		{"other binding", func(r *domain.Run) { r.App = "feishu:other" }, false},
		{"scheduled run", func(r *domain.Run) { r.Origin = nil; r.Kind = "scheduled" }, false},
		{"no sender", func(r *domain.Run) { r.User = "" }, false},
		{"compaction", func(r *domain.Run) { r.Kind = "compaction" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := feishu
			tc.change(&run)
			definitions, err := worker.definitions(context.Background(), run, domain.Agent{})
			if err != nil {
				t.Fatal(err)
			}
			found := make(map[string]bool)
			for _, definition := range definitions {
				if definition.Name == "schedule_create" || definition.Name == "schedule_pause" {
					found[definition.Name] = true
					if worker.executor(definition.Kind) == nil {
						t.Fatalf("schedule definition %q has no executor", definition.Name)
					}
				}
			}
			if found["schedule_create"] != tc.want || found["schedule_pause"] != tc.want {
				t.Fatalf("schedule definitions %v, want enabled: %v", found, tc.want)
			}
		})
	}
}

func TestScheduleReplyUsesCommittedToolResultForStandaloneOperation(t *testing.T) {
	run := domain.Run{Tools: []domain.ToolCall{{
		Definition: domain.ToolDefinition{Kind: "schedule"},
		State:      "succeeded", Result: "计划 sch_123 已保存",
	}}}
	if reply := completedScheduleReply(run); reply != "计划 sch_123 已保存" {
		t.Fatalf("standalone schedule result = %q", reply)
	}
	run.Tools = append(run.Tools, domain.ToolCall{Definition: domain.ToolDefinition{Kind: "cli"}, State: "pending"})
	if reply := completedScheduleReply(run); reply != "" {
		t.Fatalf("mixed tool requests must continue through the model, got %q", reply)
	}
}

type scheduleExecutorFixture struct{ domain.Executor }
