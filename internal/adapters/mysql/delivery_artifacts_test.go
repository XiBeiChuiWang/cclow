package mysql

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestFinalDeliveryPersistsPublishedArtifactsThroughRestartAndRetry(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	in := application.Inbox{Tenant: p.Tenant, BindingID: "bot", MessageID: "source", ChatID: "p2p:shared", Sender: "alice", Kind: "text"}
	fresh, err := store.PutInbox(ctx, in)
	check(t, err)
	if !fresh {
		t.Fatal("fixture already received")
	}
	conv, err := store.ChannelConversation(ctx, in, "agent", false)
	check(t, err)
	principal := domain.Principal{Tenant: p.Tenant, App: "feishu:bot", User: in.Sender}
	submitted, err := store.Submit(ctx, principal, conv.ID, domain.Input{Text: "publish screenshot"}, "chat", "screenshot",
		&domain.Origin{BindingID: in.BindingID, MessageID: in.MessageID, ChatID: in.ChatID})
	check(t, err)
	lease, running := claim(t, store, ctx, "artifacts", submitted)

	// A new conversation before completion must not move the old reply's files.
	next := in
	next.MessageID = "new-conversation"
	_, err = store.PutInbox(ctx, next)
	check(t, err)
	replacement, err := store.ChannelConversation(ctx, next, "agent", true)
	check(t, err)
	if replacement.ID == conv.ID {
		t.Fatal("fixture did not establish a replacement conversation")
	}

	image := domain.File{ID: "stable-image", Name: "example.png", MIME: "image/png", Size: 6500, Kind: "artifact"}
	document := domain.File{ID: "stable-document", Name: "example.pdf", MIME: "application/pdf", Size: 9800, Kind: "artifact"}
	duplicate := image
	duplicate.Name = "duplicate.png"
	running.Files = []domain.File{image, {ID: "input-file", Kind: "input"}, duplicate, {Kind: "artifact"}, document}
	running.Status = "succeeded"
	running.Result = &domain.Message{Role: "assistant", Text: "Files ready"}
	_, err = store.Step(ctx, lease, running, []domain.Message{*running.Result}, nil, nil)
	check(t, err)

	reopened, err := Open(ctx, os.Getenv("AGENT_MYSQL_TEST_DSN"))
	check(t, err)
	defer reopened.Close()
	deliveries, err := reopened.Deliveries(ctx, 20)
	check(t, err)
	var final application.Delivery
	for _, delivery := range deliveries {
		if delivery.Tenant == p.Tenant && delivery.Kind == "final" && delivery.MessageID == in.MessageID {
			final = delivery
			break
		}
	}
	want := []domain.File{image, document}
	if final.MessageID != in.MessageID || final.ConversationID != conv.ID || !slices.Equal(final.Artifacts, want) {
		t.Fatalf("wrong original-file delivery: %+v", final)
	}
	raw, err := json.Marshal(final)
	check(t, err)
	if strings.Contains(string(raw), image.Name) || strings.Contains(string(raw), conv.ID) {
		t.Fatalf("public delivery diagnostics exposed file metadata")
	}

	check(t, reopened.FinishDelivery(ctx, final.ID, "failed", "confirmed send failure"))
	check(t, reopened.RetryDelivery(ctx, p.Tenant, final.ID))
	retried, err := reopened.LookupDelivery(ctx, p.Tenant, final.ID)
	check(t, err)
	if retried.State != "queued" || retried.ConversationID != conv.ID || !slices.Equal(retried.Artifacts, want) {
		t.Fatalf("retry lost original published files: %+v", retried)
	}
}

func TestLegacyTextDeliveryWithoutArtifactMetadataRemainsReadable(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	id := newID("delivery")
	_, err := store.db.ExecContext(ctx, `INSERT INTO deliveries
		(id,tenant_id,binding_id,message_id,kind,content_text,state,next_attempt_at,created_at)
		VALUES (?,?,'bot','older-message','final','older text reply','queued',UTC_TIMESTAMP(6),UTC_TIMESTAMP(6))`, id, p.Tenant)
	check(t, err)
	got, err := store.LookupDelivery(ctx, p.Tenant, id)
	check(t, err)
	if got.Text != "older text reply" || got.ConversationID != "" || len(got.Artifacts) != 0 {
		t.Fatalf("legacy delivery no longer reads as a text reply: %+v", got)
	}
}
