package mysql_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"strings"
	"testing"
	"time"
)

func deliveryConfig() core.AgentConfig {
	c := cfg("a")
	c.DefaultOutputID = "out"
	c.Outputs = []core.WebhookEndpoint{{ID: "out", URL: "https://callback.example.com/out", SigningKeyID: "key1", SigningKeyEnv: "CALLBACK_KEY", MaxAttempts: 2}}
	return c
}
func submitDelivery(t *testing.T, s *storemysql.Store, c core.Conversation, text string) core.Run {
	t.Helper()
	r, _, e := s.SubmitRun(ctx, principal("a"), c.ID, core.CreateRun{SourceRequestID: core.NewID("source"), Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: text}}}}, core.NewID("key"), deliveryConfig())
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestTransactionalDeliverySurvivesReopenAndFencesSenders(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	run := submitDelivery(t, s, c, "question")
	claim, e := s.Claim(ctx, "agent", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s.Admit(ctx, claim.Lease)
	a, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, claim.Lease, a, core.ModelResponse{Text: "final answer", FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	page, e := s.ListDeliveries(ctx, "a", core.ListOptions{RunID: run.ID})
	if e != nil || len(page.Items) != 1 {
		t.Fatal(page, e)
	}
	d := page.Items[0]
	if _, e = s.GetDelivery(ctx, "b", d.ID); core.AsError(e).HTTPStatus != 404 {
		t.Fatal("cross tenant delivery visible", e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	first, e := reopened.ClaimDelivery(ctx, "sender1", 80*time.Millisecond)
	if e != nil || first == nil || !strings.Contains(string(first.Payload), "final answer") || first.Target.Webhook.URL != "https://callback.example.com/out" {
		t.Fatal(first, e)
	}
	if other, e := s.ClaimDelivery(ctx, "sender2", time.Second); e != nil || other != nil {
		t.Fatal("concurrent duplicate sender", other, e)
	}
	time.Sleep(100 * time.Millisecond)
	next, e := s.ClaimDelivery(ctx, "sender2", time.Second)
	if e != nil || next == nil || next.EventID != first.EventID || string(next.Payload) != string(first.Payload) {
		t.Fatal(next, e)
	}
	if e = s.CompleteDelivery(ctx, *first, core.DeliveryOutcome{Status: "delivered"}); e != core.ErrLeaseLost {
		t.Fatal("stale sender committed", e)
	}
	if e = s.CompleteDelivery(ctx, *next, core.DeliveryOutcome{Status: "delivered", RemoteID: "accepted"}); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetDelivery(ctx, "a", d.ID)
	if e != nil || saved.Status != "delivered" {
		t.Fatal(saved, e)
	}
	attempts, e := s.ListDeliveryAttempts(ctx, "a", d.ID, core.ListOptions{})
	if e != nil || len(attempts.Items) != 2 {
		t.Fatal(attempts, e)
	}
	still, e := s.GetRun(ctx, "a", run.ID)
	if e != nil || still.Status != "succeeded" {
		t.Fatal("delivery changed Run outcome", still, e)
	}
}
func TestQueuedCancellationAndPauseCreateDeliveries(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	run := submitDelivery(t, s, c, "question")
	if _, _, e := s.RequestCancel(ctx, principal("a"), run.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	page, e := s.ListDeliveries(ctx, "a", core.ListOptions{})
	if e != nil || len(page.Items) != 1 || page.Items[0].EventType != "run.canceled" {
		t.Fatal(page, e)
	}
	submitDelivery(t, s, c, "unsafe")
	claim, e := s.Claim(ctx, "agent", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Finish(ctx, claim.Lease, "needs_attention", core.Conflict("EXECUTION_UNKNOWN", "unknown")); e != nil {
		t.Fatal(e)
	}
	page, e = s.ListDeliveries(ctx, "a", core.ListOptions{})
	if e != nil || len(page.Items) != 2 {
		t.Fatal(page, e)
	}
	op, _, e := s.Redeliver(ctx, principal("a"), page.Items[0].ID, "replay")
	if e == nil {
		t.Fatal("pending delivery accepted concurrent redelivery", op)
	}
}
func TestDeliveryFailureBudgetAndManualOperation(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	run := submitDelivery(t, s, c, "q")
	s.RequestCancel(ctx, principal("a"), run.ID, "cancel")
	claim, e := s.ClaimDelivery(ctx, "sender", time.Second)
	if e != nil || claim == nil {
		t.Fatal(claim, e)
	}
	if e = s.CompleteDelivery(ctx, *claim, core.DeliveryOutcome{Status: "failed", Error: core.Conflict("REJECTED", "rejected")}); e != nil {
		t.Fatal(e)
	}
	op, dup, e := s.Redeliver(ctx, principal("a"), claim.ID, "manual")
	if e != nil || dup || op.Kind != "redelivery" {
		t.Fatal(op, e)
	}
	again, dup, e := s.Redeliver(ctx, principal("a"), claim.ID, "manual")
	if e != nil || !dup || again.ID != op.ID {
		t.Fatal(again, e)
	}
	active, e := s.GetOperation(ctx, "a", op.ID)
	if e != nil || active.Status != "queued" {
		t.Fatal(active, e)
	}
	claim, e = s.ClaimDelivery(ctx, "sender", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CompleteDelivery(ctx, *claim, core.DeliveryOutcome{Status: "delivered"}); e != nil {
		t.Fatal(e)
	}
	active, e = s.GetOperation(context.Background(), "a", op.ID)
	if e != nil || active.Status != "succeeded" {
		t.Fatal(active, e)
	}
	ops, e := s.ListOperations(ctx, "a", core.ListOptions{Kind: "redelivery"})
	if e != nil || len(ops.Items) != 1 {
		t.Fatal(ops, e)
	}
}

func TestMultipartDeliveryCursorAndMaintenanceExclusion(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	conf := cfg("a")
	conf.BindingKind = "feishu"
	conf.Feishu = &core.FeishuConfig{AppID: "app", DefaultChatID: "chat"}
	_, _, e := s.SubmitRun(ctx, principal("a"), c.ID, core.CreateRun{SourceRequestID: "long", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "question"}}}}, "long", conf)
	if e != nil {
		t.Fatal(e)
	}
	agent, e := s.Claim(ctx, "agent", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s.Admit(ctx, agent.Lease)
	a, e := s.StartAttempt(ctx, agent.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	text := strings.Repeat("中", 6000)
	if e = s.CommitResponse(ctx, agent.Lease, a, core.ModelResponse{Text: text, FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	first, e := s.ClaimDelivery(ctx, "sender", time.Second)
	if e != nil || first == nil || first.PartCount != 2 || len(first.Text) > 10000 {
		t.Fatal(first, e)
	}
	if e = s.CompleteDelivery(ctx, *first, core.DeliveryOutcome{Status: "delivered", RemoteID: "part1"}); e != nil {
		t.Fatal(e)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	time.Sleep(1100 * time.Millisecond)
	second, e := reopened.ClaimDelivery(ctx, "new", time.Second)
	if e != nil || second == nil || second.Part != 1 || first.Text+second.Text != text {
		t.Fatal(second, e)
	}
	if e = reopened.CompleteDelivery(ctx, *second, core.DeliveryOutcome{Status: "failed", Error: core.Conflict("REJECTED", "rejected")}); e != nil {
		t.Fatal(e)
	}
	if _, _, e = reopened.Redeliver(ctx, principal("a"), second.ID, "resume-parts"); e != nil {
		t.Fatal(e)
	}
	resumed, e := reopened.ClaimDelivery(ctx, "resume", time.Second)
	if e != nil || resumed == nil || resumed.Part != 1 || resumed.Text != second.Text {
		t.Fatalf("redelivery cursor mismatch: error=%v", e)
	}
	if e = reopened.CompleteDelivery(ctx, *resumed, core.DeliveryOutcome{Status: "delivered", RemoteID: "part2"}); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.SubmitCompaction(ctx, principal("a"), c.ID, "", "compact", deliveryConfig()); e != nil {
		t.Fatal(e)
	}
	maintenance, e := s.Claim(ctx, "maintenance", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CompleteMaintenance(ctx, maintenance.Lease); e != nil {
		t.Fatal(e)
	}
	page, e := s.ListDeliveries(ctx, "a", core.ListOptions{})
	if e != nil || len(page.Items) != 1 {
		t.Fatal("maintenance produced user delivery", page, e)
	}
}

func TestInterruptedDeliveryRecoveryExhaustsFiniteBudget(t *testing.T) {
	s, _ := setup(t)
	c := conversation(t, s, "a", "")
	r := submitDelivery(t, s, c, "q")
	s.RequestCancel(ctx, principal("a"), r.ID, "cancel")
	for i := 0; i < 2; i++ {
		claim, e := s.ClaimDelivery(ctx, "sender", 10*time.Millisecond)
		if e != nil || claim == nil {
			t.Fatal(claim, e)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if claim, e := s.ClaimDelivery(ctx, "new", time.Second); e != nil || claim != nil {
		t.Fatal("interrupted sends retried forever", claim, e)
	}
	page, e := s.ListDeliveries(ctx, "a", core.ListOptions{})
	if e != nil || len(page.Items) != 1 || page.Items[0].Status != "failed" || page.Items[0].Attempts != 2 {
		t.Fatal(page, e)
	}
}
