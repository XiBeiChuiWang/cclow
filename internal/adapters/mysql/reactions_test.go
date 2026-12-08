package mysql

import (
	"context"
	"os"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestProcessingReactionFencesFinalAndSurvivesReopen(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	reaction, final := queueReactionAndReply(t, store, ctx, p, "rxn_slow", false)

	attempt, err := store.BeginDelivery(ctx, reaction.ID)
	check(t, err)
	check(t, store.AuthorizeProcessingReaction(ctx, reaction.ID, attempt))
	check(t, store.PutDelivery(ctx, final))
	_, err = store.BeginDelivery(ctx, final.ID)
	expect(t, err, domain.ErrConflict)
	check(t, store.CompleteProcessingReaction(ctx, reaction.ID, attempt, "sent", "", "feishu_reaction_id"))

	reopened, err := Open(ctx, os.Getenv("AGENT_MYSQL_TEST_DSN"))
	check(t, err)
	defer reopened.Close()
	id, state, err := reopened.ProcessingReaction(ctx, final)
	check(t, err)
	if id != "feishu_reaction_id" || state != "sent" {
		t.Fatalf("reopened reaction %q in %q state", id, state)
	}
	finalAttempt, err := reopened.BeginDelivery(ctx, final.ID)
	check(t, err)
	expect(t, reopened.AuthorizeFinalReply(ctx, final.ID, finalAttempt), domain.ErrConflict)
	expect(t, reopened.ConfirmReactionRemoval(ctx, final.ID, finalAttempt+1), domain.ErrConflict)
	check(t, reopened.ConfirmReactionRemoval(ctx, final.ID, finalAttempt))
	check(t, reopened.AuthorizeFinalReply(ctx, final.ID, finalAttempt))
	check(t, reopened.CompleteDelivery(ctx, final.ID, finalAttempt, "sent", ""))
	id, state, err = store.ProcessingReaction(ctx, final)
	check(t, err)
	if id != "" || state != "" {
		t.Fatalf("cleared reaction remained pending: %q %q", id, state)
	}
}

func TestFinalQueuedBeforeReactionSkipsAddAndLegacyText(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	reaction, final := queueReactionAndReply(t, store, ctx, p, "rxn_fast", true)

	finalAttempt, err := store.BeginDelivery(ctx, final.ID)
	check(t, err)
	_, err = store.BeginDelivery(ctx, reaction.ID)
	expect(t, err, domain.ErrConflict)
	d, err := store.LookupDelivery(ctx, p.Tenant, reaction.ID)
	check(t, err)
	if d.State != "skipped" || d.Attempts != 0 {
		t.Fatalf("late reaction was not skipped: %+v", d)
	}
	check(t, store.AuthorizeFinalReply(ctx, final.ID, finalAttempt))
	check(t, store.CompleteDelivery(ctx, final.ID, finalAttempt, "sent", ""))

	legacy := application.Delivery{ID: newID("delivery"), Tenant: p.Tenant, BindingID: "bot", MessageID: "legacy", Kind: "processing"}
	_, err = store.db.ExecContext(ctx, `INSERT INTO deliveries
		(id,tenant_id,binding_id,message_id,kind,content_text,state,next_attempt_at,created_at)
		VALUES (?,?,?,?,?,'','queued',UTC_TIMESTAMP(6),UTC_TIMESTAMP(6))`, legacy.ID, legacy.Tenant, legacy.BindingID, legacy.MessageID, legacy.Kind)
	check(t, err)
	_, err = store.BeginDelivery(ctx, legacy.ID)
	expect(t, err, domain.ErrInvalid)
	due, err := store.Deliveries(ctx, 100)
	check(t, err)
	for _, item := range due {
		if item.ID == legacy.ID {
			t.Fatal("unsupported delivery kind was queued")
		}
	}
}

func queueReactionAndReply(t *testing.T, store *Store, ctx context.Context, p domain.Principal, msg string, finalQueued bool) (application.Delivery, application.Delivery) {
	t.Helper()
	in := application.Inbox{Tenant: p.Tenant, BindingID: "bot", MessageID: msg, ChatID: "thread", Sender: "alice", Kind: "text", Text: "question"}
	_, err := store.PutInbox(ctx, in)
	check(t, err)
	c, err := store.ChannelConversation(ctx, in, "agent", false)
	check(t, err)
	_, err = store.Submit(ctx, domain.Principal{Tenant: p.Tenant, App: "feishu:bot", User: "alice"}, c.ID, domain.Input{Text: in.Text}, "chat", msg, &domain.Origin{BindingID: "bot", MessageID: msg, ChatID: in.ChatID})
	check(t, err)
	items, err := store.ListDeliveries(ctx, p.Tenant, 10)
	check(t, err)
	if len(items) != 1 || items[0].Kind != "processing_reaction" || items[0].Text != "" {
		t.Fatalf("submission produced wrong processing delivery: %+v", items)
	}
	final := application.Delivery{ID: newID("delivery"), Tenant: p.Tenant, BindingID: "bot", MessageID: msg, Kind: "final", Text: "answer"}
	if finalQueued {
		check(t, store.PutDelivery(ctx, final))
	}
	return items[0], final
}

func TestInterruptedPreflightWithoutPostDoesNotBlockFinal(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	reaction, final := queueReactionAndReply(t, store, ctx, p, "rxn_interrupted", false)
	attempt, err := store.BeginDelivery(ctx, reaction.ID)
	check(t, err)
	check(t, store.PutDelivery(ctx, final))
	_, err = store.db.ExecContext(ctx, "UPDATE deliveries SET next_attempt_at=UTC_TIMESTAMP(6) WHERE id=?", reaction.ID)
	check(t, err)
	_, err = store.Deliveries(ctx, 20)
	check(t, err)
	expect(t, store.AuthorizeProcessingReaction(ctx, reaction.ID, attempt), domain.ErrConflict)
	finalAttempt, err := store.BeginDelivery(ctx, final.ID)
	check(t, err)
	id, state, err := store.ProcessingReaction(ctx, final)
	check(t, err)
	if id != "" || state != "queued" {
		t.Fatalf("interrupted preflight was treated as a possible post: %q %q", id, state)
	}
	check(t, store.AuthorizeFinalReply(ctx, final.ID, finalAttempt))
	check(t, store.CompleteDelivery(ctx, final.ID, finalAttempt, "sent", ""))
}

func TestInterruptedFinalCleanupBeforeReplyCanRetry(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	_, final := queueReactionAndReply(t, store, ctx, p, "rxn_interrupted_final", true)
	attempt, err := store.BeginDelivery(ctx, final.ID)
	check(t, err)
	_, err = store.db.ExecContext(ctx, "UPDATE deliveries SET next_attempt_at=UTC_TIMESTAMP(6) WHERE id=?", final.ID)
	check(t, err)
	_, err = store.Deliveries(ctx, 20)
	check(t, err)
	settled, err := store.LookupDelivery(ctx, p.Tenant, final.ID)
	check(t, err)
	if settled.State != "queued" || settled.Attempts != attempt {
		t.Fatalf("interrupted cleanup became an uncertain reply: %+v", settled)
	}
	expect(t, store.AuthorizeFinalReply(ctx, final.ID, attempt), domain.ErrConflict)
}
