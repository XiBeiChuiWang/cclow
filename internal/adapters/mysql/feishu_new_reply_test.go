package mysql

import (
	"context"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestFeishuNewCommandQueuesAnAuthorizedConfirmation(t *testing.T) {
	store, ctx := openTestStore(t)
	tenant := fixture(t, store, ctx).Tenant
	in, first := rotateFeishuConversation(t, ctx, store, tenant, "reset")
	replay, err := store.ChannelConversation(ctx, in, "agent", true)
	check(t, err)
	if replay.ID != first.ID {
		t.Fatal("Feishu replay rotated the conversation a second time")
	}
	rows, err := store.Deliveries(ctx, 100)
	check(t, err)
	var confirmation application.Delivery
	for _, row := range rows {
		if row.Tenant == tenant && row.MessageID == in.MessageID {
			if confirmation.ID != "" {
				t.Fatal("duplicate Feishu confirmations")
			}
			confirmation = row
		}
	}
	if confirmation.Kind != "final" || confirmation.Text != "已开始新会话。" || confirmation.ConversationID != first.ID {
		t.Fatalf("unexpected confirmation: %+v", confirmation)
	}
	attempt, err := store.BeginDelivery(ctx, confirmation.ID)
	check(t, err)
	check(t, store.AuthorizeFinalReply(ctx, confirmation.ID, attempt))
	check(t, store.CompleteDelivery(ctx, confirmation.ID, attempt, "sent", ""))
}

func TestRecoverNewConversationReplyForCurrentConversationOnly(t *testing.T) {
	store, ctx := openTestStore(t)
	tenant := fixture(t, store, ctx).Tenant
	first, _ := rotateFeishuConversation(t, ctx, store, tenant, "first-reset")
	last, conversation := rotateFeishuConversation(t, ctx, store, tenant, "latest-reset")
	_, err := store.db.ExecContext(ctx, "UPDATE deliveries SET kind='command',conversation_id=NULL WHERE tenant_id=?", tenant)
	check(t, err)

	check(t, recoverNewConversationReplies(ctx, store.db))
	check(t, recoverNewConversationReplies(ctx, store.db))
	var restored int
	err = store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM deliveries
		WHERE tenant_id=? AND kind='final' AND state='queued' AND message_id=? AND conversation_id=?`,
		tenant, last.MessageID, conversation.ID).Scan(&restored)
	check(t, err)
	var earlier int
	err = store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM deliveries WHERE tenant_id=? AND kind='final' AND message_id=?",
		tenant, first.MessageID).Scan(&earlier)
	check(t, err)
	if restored != 1 || earlier != 0 {
		t.Fatalf("restored latest confirmations = %d, superseded = %d", restored, earlier)
	}
}

func rotateFeishuConversation(t *testing.T, ctx context.Context, store *Store, tenant, message string) (application.Inbox, domain.Conversation) {
	t.Helper()
	in := application.Inbox{
		Tenant: tenant, BindingID: "bot", MessageID: message, ChatID: "p2p:chat", Sender: "ou_user",
		Kind: "text", Payload: `{"app_id":"cli_test","command":"/new","authorized":true}`,
	}
	_, err := store.PutInbox(ctx, in)
	check(t, err)
	c, err := store.ChannelConversation(ctx, in, "agent", true)
	check(t, err)
	return in, c
}
