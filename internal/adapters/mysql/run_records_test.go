package mysql

import (
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestRunRecordsGroupRunsAndKeepFeishuTopicType(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	create(t, store, ctx, p, "unused")
	p.App = "debug:admin"
	debug := create(t, store, ctx, p, "debug")
	submit(t, store, ctx, p, debug, "debug", "调试消息")

	in := application.Inbox{Tenant: p.Tenant, BindingID: "bot", ChatID: "group:oc_group:thread:omt_topic", Sender: "ou_sender"}
	p.App, p.User = "feishu:bot", in.Sender
	var topic domain.Conversation
	for _, message := range []string{"first", "second"} {
		in.MessageID = message
		_, err := store.PutInbox(ctx, in)
		check(t, err)
		topic, err = store.ChannelConversation(ctx, in, "agent", false)
		check(t, err)
		_, err = store.Submit(ctx, p, topic.ID, domain.Input{Text: message}, "chat", message,
			&domain.Origin{BindingID: in.BindingID, ChatID: in.ChatID, MessageID: in.MessageID})
		check(t, err)
	}
	rows, err := store.ListRunConversations(ctx, p.Tenant, application.RunConversationFilter{Limit: 10})
	check(t, err)
	if len(rows) != 2 || rows[0].ID != topic.ID || rows[0].Type != "feishu_topic" ||
		rows[0].CurrentRunID == rows[0].Latest.ID || rows[0].Latest.Preview != "second" || rows[1].Type != "debug" {
		t.Fatalf("unexpected conversation history: %+v", rows)
	}
	page, err := store.ListRunConversations(ctx, p.Tenant, application.RunConversationFilter{Status: "queued", Limit: 1, Offset: 1})
	check(t, err)
	if len(page) != 1 || page[0].ID != debug.ID {
		t.Fatalf("unexpected second page: %+v", page)
	}
	runs, err := store.ListConversationRuns(ctx, p.Tenant, topic.ID, 10, 0)
	check(t, err)
	if len(runs) != 2 || runs[0].Preview != "second" || runs[1].Preview != "first" {
		t.Fatalf("unexpected topic runs: %+v", runs)
	}
}
