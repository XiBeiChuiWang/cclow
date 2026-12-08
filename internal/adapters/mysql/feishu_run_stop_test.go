package mysql

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func TestFeishuRunStopsAndQueuesFailureReply(t *testing.T) {
	for _, tc := range []struct {
		name, block, wantCode, wantReplyText string
		enabled                              bool
	}{
		{"default pauses unknown tool", "", "TOOL_RESULT_UNKNOWN", "", false},
		{"unknown tool", "", "TOOL_RESULT_UNKNOWN", "结果无法确认", true},
		{"tool deadline", "tool", "RUN_DEADLINE_EXCEEDED", "超时", true},
		{"model deadline", "model", "RUN_DEADLINE_EXCEEDED", "超时", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, ctx := openTestStore(t)
			p := fixture(t, store, ctx)
			p.App = "feishu:bot"
			configuredAgent(t, ctx, store, p.Tenant, domain.Policy{MaxSeconds: 1})
			inbox := application.Inbox{Tenant: p.Tenant, BindingID: "bot", MessageID: "first", ChatID: "p2p:chat", Sender: p.User, Kind: "text"}
			_, err := store.PutInbox(ctx, inbox)
			check(t, err)
			conversation, err := store.ChannelConversation(ctx, inbox, "agent", false)
			check(t, err)
			first, err := store.Submit(ctx, p, conversation.ID, domain.Input{Text: "first"}, "chat", "first",
				&domain.Origin{BindingID: inbox.BindingID, MessageID: inbox.MessageID, ChatID: inbox.ChatID})
			check(t, err)
			second := submit(t, store, ctx, p, conversation, "second", "next turn")
			executions := 0
			worker := &runtime.Worker{
				StopFeishuOnUnknownTool: tc.enabled,
				Store:                   store,
				Model: modelFunc(func(ctx context.Context, _ domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
					if tc.block == "model" {
						<-ctx.Done()
						return domain.ModelResponse{}, ctx.Err()
					}
					return domain.ModelResponse{Calls: []domain.ToolCall{
						{ID: "first-tool", Name: "file_read", Arguments: json.RawMessage(`{"path":"first.txt"}`)},
						{ID: "second-tool", Name: "file_read", Arguments: json.RawMessage(`{"path":"second.txt"}`)},
					}}, nil
				}),
				Local: testExecutor{execute: func(ctx context.Context, _ domain.Invocation) domain.ToolResult {
					executions++
					if tc.block == "tool" {
						<-ctx.Done()
					}
					return domain.ToolResult{State: "unknown", Text: "tool evidence"}
				}},
			}
			check(t, worker.ProcessNext(ctx, "feishu-stop-worker"))
			if !tc.enabled {
				paused := requireRunStatus(t, ctx, store, p, first.ID, "needs_attention")
				if paused.PausedAt == nil || paused.ErrorCode != tc.wantCode || executions != 1 {
					t.Fatalf("default policy did not preserve the uncertain call: %+v", paused)
				}
				return
			}
			end := requireRunStatus(t, ctx, store, p, first.ID, "failed")
			if end.EndedAt == nil || end.ErrorCode != tc.wantCode || end.PausedAt != nil {
				t.Fatalf("expected terminal failure %s, got %+v", tc.wantCode, end)
			}
			if tc.block != "model" && (executions != 1 || len(end.Tools) != 2 || end.Tools[0].State != "unknown" ||
				end.Tools[0].Result != "tool evidence" || end.Tools[1].State != "skipped") {
				t.Fatalf("unexpected tool replay or lost evidence: %+v", end.Tools)
			}
			current, err := store.GetConversation(ctx, p, conversation.ID)
			check(t, err)
			if current.HeadRunID != second.ID {
				t.Fatalf("queue head %s, want %s", current.HeadRunID, second.ID)
			}
			rows, err := store.Deliveries(ctx, 20)
			check(t, err)
			for _, reply := range rows {
				if reply.Tenant == p.Tenant && reply.Kind == "final" && reply.MessageID == inbox.MessageID {
					if !strings.Contains(reply.Text, "已停止") || !strings.Contains(reply.Text, tc.wantReplyText) {
						t.Fatalf("failure reply = %q", reply.Text)
					}
					return
				}
			}
			t.Fatal("the Feishu delivery queue did not include a terminal reply")
		})
	}
}
