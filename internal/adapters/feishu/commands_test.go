package feishu

import (
	"context"
	"encoding/json"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestAuthorizedSlashCommandsReachCorrectConversationOperations(t *testing.T) {
	ctx := context.Background()
	resource := botResource("bot", "cli_bot")
	config := bindingConfig{AppID: "cli_bot", Secret: "secret", AgentID: "agent", GroupMode: "all", GroupOperators: []string{"ou_operator"}}
	resource.Data, _ = json.Marshal(config)
	store := &commandFixture{postFixture: postFixture{fixtureStore: fixtureStore{bindings: []domain.Resource{resource}}}}
	m := New(store, fixtureCredentials{}, nil)

	process := func(text string) {
		t.Helper()
		content, err := json.Marshal(map[string]string{"text": text})
		if err != nil {
			t.Fatal(err)
		}
		in, accepted, err := decodeInbox(eventWithContent(t, "text", string(content)), resource, config, "ou_bot")
		if err != nil || !accepted {
			t.Fatalf("command was not accepted: %+v %v", in, err)
		}
		if err := m.processInbox(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	process("@_user_1 /compact　保留订单编号")
	if store.rotations != 0 || store.submissions != 1 || store.kind != "compaction" ||
		store.principal.App != "feishu:bot" || store.principal.User != "ou_operator" ||
		store.origin.ChatID != "group:oc_group:thread:omt_topic" || store.origin.MessageID != "om_original" ||
		store.input.Text != "保留订单编号" {
		t.Fatalf("wrong compaction context: %+v", store)
	}
	process("@_user_1 /new")
	if store.rotations != 1 || store.submissions != 1 {
		t.Fatalf("/new must rotate once without submitting a Run: %+v", store)
	}

	// A permission revoked after the event was received must prevent both
	// conversation rotation and task submission on durable replay.
	config.GroupOperators = nil
	store.bindings[0].Data, _ = json.Marshal(config)
	config.GroupOperators = []string{"ou_operator"}
	process("@_user_1 /new")
	if store.rotations != 1 || store.submissions != 1 || store.rejections != 1 {
		t.Fatalf("revoked operator executed a queued command: %+v", store)
	}
}

type commandFixture struct {
	postFixture
	rotations, submissions, rejections int
	principal                          domain.Principal
	origin                             domain.Origin
	kind                               string
}

func (f *commandFixture) ChannelConversation(_ context.Context, _ application.Inbox, _ string, force bool) (domain.Conversation, error) {
	if force {
		f.rotations++
	}
	return domain.Conversation{ID: "conversation"}, nil
}

func (f *commandFixture) Submit(_ context.Context, principal domain.Principal, _ string, input domain.Input, kind, _ string, origin *domain.Origin) (domain.Run, error) {
	f.submissions++
	f.principal, f.input, f.kind, f.origin = principal, input, kind, *origin
	return domain.Run{ID: "run"}, nil
}

func (f *commandFixture) RetryInbox(context.Context, application.Inbox, string) error { return nil }

func (f *commandFixture) RejectInbox(context.Context, application.Inbox, string) error {
	f.rejections++
	return nil
}
