package delivery_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func queuedDelivery(t *testing.T, url string) (*storemysql.Store, string, core.Delivery) {
	t.Helper()
	ctx := context.Background()
	dsn := testutil.MySQLDSN(t)
	s, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "app"}
	c, _, e := s.CreateConversation(ctx, p, core.CreateConversation{AgentID: "agent", BindingID: "binding"}, "conv")
	if e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "binding", DefaultOutputID: "out", Outputs: []core.WebhookEndpoint{{ID: "out", URL: url, SigningKeyID: "key1", SigningKeyEnv: "TEST_OUT_KEY", MaxAttempts: 2}}}
	r, _, e := s.SubmitRun(ctx, p, c.ID, core.CreateRun{SourceRequestID: "source", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "q"}}}}, "submit", cfg)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.RequestCancel(ctx, p, r.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	page, e := s.ListDeliveries(ctx, "a", core.ListOptions{})
	if e != nil || len(page.Items) != 1 {
		t.Fatal(page, e)
	}
	return s, dsn, page.Items[0]
}
func TestDeliveryWorkerRetriesAcrossReopenAndBlocksDisabledTarget(t *testing.T) {
	t.Setenv("TEST_OUT_KEY", "secret")
	var calls atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	}))
	defer host.Close()
	s, dsn, d := queuedDelivery(t, host.URL)
	w := delivery.NewWorker(s, delivery.NewSender(nil), delivery.Options{})
	if worked, e := w.Once(context.Background()); e != nil || !worked {
		t.Fatal(worked, e)
	}
	reopened, e := storemysql.Open(context.Background(), dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	next := delivery.NewWorker(reopened, delivery.NewSender(nil), delivery.Options{PollInterval: 10 * time.Millisecond})
	next.Start(context.Background())
	defer next.Close(context.Background())
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		saved, e := s.GetDelivery(context.Background(), "a", d.ID)
		if e != nil {
			t.Fatal(e)
		}
		if saved.Status == "delivered" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	saved, e := s.GetDelivery(context.Background(), "a", d.ID)
	if e != nil || saved.Status != "delivered" || calls.Load() != 2 {
		t.Fatal(saved, e, calls.Load())
	}
	next.Close(context.Background())
	_, _, e = s.Redeliver(context.Background(), core.Principal{TenantID: "a", SubjectID: "app", SubjectType: "application"}, d.ID, "again")
	if e != nil {
		t.Fatal(e)
	}
	blocked := delivery.NewWorker(s, delivery.NewSender(nil), delivery.Options{Enabled: func(core.DeliveryClaim) bool { return false }})
	if _, e = blocked.Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	saved, _ = s.GetDelivery(context.Background(), "a", d.ID)
	if saved.Status != "blocked" || calls.Load() != 2 {
		t.Fatal("disabled target was sent", saved, calls.Load())
	}
}

func TestDeliveryPolicyFailureRetriesWithoutSendingOrBlocking(t *testing.T) {
	var calls atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(204) }))
	defer host.Close()
	s, _, d := queuedDelivery(t, host.URL)
	worker := delivery.NewWorker(s, delivery.NewSender(nil), delivery.Options{Policy: func(context.Context, core.DeliveryClaim) (bool, error) { return false, core.ErrLeaseLost }})
	if _, e := worker.Once(t.Context()); e != nil {
		t.Fatal(e)
	}
	saved, e := s.GetDelivery(t.Context(), "a", d.ID)
	if e != nil || saved.Status != "pending" || calls.Load() != 0 {
		t.Fatal(saved, e, calls.Load())
	}
}
