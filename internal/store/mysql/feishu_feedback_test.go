package mysql_test

import (
	"context"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
)

type feedbackQueue interface {
	ClaimFeishuFeedback(context.Context, string, time.Duration) (*core.DeliveryClaim, error)
}

func submitFeishuFeedback(t *testing.T, s *storemysql.Store, c core.Conversation, source string) core.Run {
	t.Helper()
	conf := cfg("a")
	conf.BindingKind = "feishu"
	conf.Feishu = &core.FeishuConfig{AppID: "app", APIBase: "https://open.feishu.cn", AppSecretEnv: "secret"}
	r, _, err := s.SubmitRun(ctx, principal("a"), c.ID, core.CreateRun{SourceRequestID: source, TriggerType: "feishu", ProtocolEventID: "envelope-" + source, Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "hello"}}}, Reply: &core.FeishuReply{ChatID: "chat", MessageID: "om_" + source}}, source, conf)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFeishuFeedbackIsDurableAndDeduplicatedBeforeModel(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	r := submitFeishuFeedback(t, s, c, "same")
	again := submitFeishuFeedback(t, s, c, "same")
	page, err := s.ListDeliveries(ctx, "a", core.ListOptions{RunID: r.ID})
	if err != nil || r.ID != again.ID || len(page.Items) != 1 || page.Items[0].EventType != "channel.feishu.received" {
		t.Fatalf("missing durable deduplicated receipt: %+v %v", page, err)
	}
	reopened, err := storemysql.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	q, ok := any(reopened).(feedbackQueue)
	if !ok {
		t.Fatal("store lacks dedicated feedback claim lane")
	}
	receipt, err := q.ClaimFeishuFeedback(ctx, "feedback", time.Second)
	if err != nil || receipt == nil || receipt.RunID != r.ID {
		t.Fatal(receipt, err)
	}
	if normal, err := s.ClaimDelivery(ctx, "answer", time.Second); err != nil || normal != nil {
		t.Fatal("receipt leaked into answer worker", normal, err)
	}
	if _, err := s.GetDelivery(ctx, "other", receipt.ID); core.AsError(err).HTTPStatus != 404 {
		t.Fatal("cross tenant receipt", err)
	}
}

func TestFeishuFeedbackCleanupWaitsForReceiptButNotRetryingAnswer(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	r := submitFeishuFeedback(t, s, c, "one")
	q, ok := any(s).(feedbackQueue)
	if !ok {
		t.Fatal("missing feedback queue")
	}
	receipt, err := q.ClaimFeishuFeedback(ctx, "receipt", time.Second)
	if err != nil || receipt == nil {
		t.Fatal(receipt, err)
	}
	// Completion races an in-flight reaction request.
	if _, _, err = s.RequestCancel(ctx, principal("a"), r.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	if cleanup, err := q.ClaimFeishuFeedback(ctx, "cleanup", time.Second); err != nil || cleanup != nil {
		t.Fatal("cleanup raced receipt", cleanup, err)
	}
	if answer, err := s.ClaimDelivery(ctx, "answer", time.Second); err != nil || answer != nil {
		t.Fatal("answer raced receipt", answer, err)
	}
	if err = s.CompleteDelivery(ctx, *receipt, core.DeliveryOutcome{Status: "delivered", RemoteID: "reaction", FeishuFeedback: &core.FeishuFeedbackState{ReactionID: "reaction"}}); err != nil {
		t.Fatal(err)
	}
	answer, err := s.ClaimDelivery(ctx, "answer", time.Second)
	if err != nil || answer == nil || answer.EventType != "run.canceled" {
		t.Fatal(answer, err)
	}
	if err = s.CompleteDelivery(ctx, *answer, core.DeliveryOutcome{Status: "retry"}); err != nil {
		t.Fatal(err)
	}
	reopened, err := storemysql.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	cleanup, err := any(reopened).(feedbackQueue).ClaimFeishuFeedback(ctx, "cleanup", time.Second)
	if err != nil || cleanup == nil || cleanup.FeishuFeedback == nil || cleanup.FeishuFeedback.ReactionID != "reaction" {
		t.Fatal("cleanup lost reaction or was blocked by answer", cleanup, err)
	}
	// A new message in the same conversation gets immediate acknowledgement,
	// despite the old answer being in backoff and cleanup being in flight.
	next := submitFeishuFeedback(t, s, c, "two")
	nextReceipt, err := q.ClaimFeishuFeedback(ctx, "receipt2", time.Second)
	if err != nil || nextReceipt == nil || nextReceipt.RunID != next.ID {
		t.Fatal("old answer blocked new receipt", nextReceipt, err)
	}
}

func TestFeishuFeedbackExpiredLeasePreservesUncertainReaction(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	r := submitFeishuFeedback(t, s, c, "crash")
	q, ok := any(s).(feedbackQueue)
	if !ok {
		t.Fatal("missing feedback queue")
	}
	stale, err := q.ClaimFeishuFeedback(ctx, "crashed", 10*time.Millisecond)
	if err != nil || stale == nil {
		t.Fatal(stale, err)
	}
	time.Sleep(20 * time.Millisecond)
	recovered, err := q.ClaimFeishuFeedback(ctx, "recovered", time.Second)
	if err != nil || recovered == nil || recovered.FeishuFeedback == nil || !recovered.FeishuFeedback.Uncertain {
		t.Fatal("uncertainty lost", recovered, err)
	}
	if err = s.CompleteDelivery(ctx, *stale, core.DeliveryOutcome{Status: "delivered"}); err != core.ErrLeaseLost {
		t.Fatal("stale feedback committed", err)
	}
	if err = s.CompleteDelivery(ctx, *recovered, core.DeliveryOutcome{Status: "retry"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.RequestCancel(ctx, principal("a"), r.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	cleanup, err := q.ClaimFeishuFeedback(ctx, "cleanup", time.Second)
	if err != nil || cleanup == nil || cleanup.FeishuFeedback == nil || !cleanup.FeishuFeedback.Uncertain {
		t.Fatal("cleanup cannot recover orphan reaction", cleanup, err)
	}
	answer, err := s.ClaimDelivery(ctx, "answer", time.Second)
	if err != nil || answer == nil {
		t.Fatal("feedback failure blocked answer", answer, err)
	}
}

func TestFeishuCleanupKeepsRecoveredReactionAcrossRetry(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	r := submitFeishuFeedback(t, s, c, "recover")
	q := any(s).(feedbackQueue)
	receipt, err := q.ClaimFeishuFeedback(ctx, "receipt", time.Second)
	if err != nil || receipt == nil {
		t.Fatal(receipt, err)
	}
	if err = s.CompleteDelivery(ctx, *receipt, core.DeliveryOutcome{Status: "failed", FeishuFeedback: &core.FeishuFeedbackState{Uncertain: true}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.RequestCancel(ctx, principal("a"), r.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	cleanup, err := q.ClaimFeishuFeedback(ctx, "cleanup", time.Second)
	if err != nil || cleanup == nil {
		t.Fatal(cleanup, err)
	}
	if err = s.CompleteDelivery(ctx, *cleanup, core.DeliveryOutcome{Status: "retry", FeishuFeedback: &core.FeishuFeedbackState{ReactionID: "recovered-id"}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2100 * time.Millisecond)
	next, err := q.ClaimFeishuFeedback(ctx, "cleanup2", time.Second)
	if err != nil || next == nil || next.FeishuFeedback == nil || next.FeishuFeedback.ReactionID != "recovered-id" {
		t.Fatal("recovered reaction was discarded on retry", next, err)
	}
}

func TestFeishuReceiptsTakePriorityOverCleanupRetries(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	r := submitFeishuFeedback(t, s, c, "old")
	q := any(s).(feedbackQueue)
	receipt, err := q.ClaimFeishuFeedback(ctx, "receipt", time.Second)
	if err != nil || receipt == nil {
		t.Fatal(receipt, err)
	}
	if err = s.CompleteDelivery(ctx, *receipt, core.DeliveryOutcome{Status: "delivered", FeishuFeedback: &core.FeishuFeedbackState{ReactionID: "r"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.RequestCancel(ctx, principal("a"), r.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	cleanup, err := q.ClaimFeishuFeedback(ctx, "cleanup", time.Second)
	if err != nil || cleanup == nil {
		t.Fatal(cleanup, err)
	}
	if err = s.CompleteDelivery(ctx, *cleanup, core.DeliveryOutcome{Status: "retry"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2100 * time.Millisecond)
	next := submitFeishuFeedback(t, s, c, "new")
	first, err := q.ClaimFeishuFeedback(ctx, "feedback", time.Second)
	if err != nil || first == nil || first.RunID != next.ID || first.EventType != core.FeishuReceivedEvent {
		t.Fatal("old cleanup delayed new acknowledgement", first, err)
	}
}
