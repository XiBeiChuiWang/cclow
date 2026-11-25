package httpapi_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
	"testing"
	"time"
)

func TestDeliveryReadAndRedeliveryAPIKeepTenantScope(t *testing.T) {
	f := setup(t, provider(answer))
	f.runtime.Close(context.Background())
	p := core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "app"}
	c, _, e := f.store.CreateConversation(context.Background(), p, core.CreateConversation{BindingID: "binding", AgentID: "agent"}, "delivery-conv")
	if e != nil {
		t.Fatal(e)
	}
	cfg := core.AgentConfig{TenantID: "a", AgentID: "agent", BindingID: "binding", DefaultOutputID: "out", Outputs: []core.WebhookEndpoint{{ID: "out", URL: "https://callback.example.com/out", SigningKeyID: "key1", SigningKeyEnv: "TOP_SECRET_REFERENCE"}}}
	run, _, e := f.store.SubmitRun(context.Background(), p, c.ID, core.CreateRun{SourceRequestID: "one", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "q"}}}}, "delivery-submit", cfg)
	if e != nil {
		t.Fatal(e)
	}
	f.store.RequestCancel(context.Background(), p, run.ID, "delivery-cancel")
	res, raw := f.request(t, "GET", "/v1/deliveries?run_id="+run.ID, "key-a", "", nil)
	expect(t, res, raw, 200)
	page := decode[core.Page[core.Delivery]](t, raw)
	if len(page.Items) != 1 || strings.Contains(string(raw), "TOP_SECRET_REFERENCE") || strings.Contains(string(raw), "_payload") {
		t.Fatal(string(raw))
	}
	id := page.Items[0].ID
	res, raw = f.request(t, "GET", "/v1/deliveries/"+id, "key-b", "", nil)
	expect(t, res, raw, 404)
	res, raw = f.request(t, "GET", "/v1/deliveries/"+id, "denied", "", nil)
	expect(t, res, raw, 404)
	claim, e := f.store.ClaimDelivery(context.Background(), "sender", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.store.CompleteDelivery(context.Background(), *claim, core.DeliveryOutcome{Status: "failed"}); e != nil {
		t.Fatal(e)
	}
	res, raw = f.request(t, "GET", "/v1/deliveries/"+id+"/attempts", "key-a", "", nil)
	expect(t, res, raw, 200)
	if len(decode[core.Page[core.DeliveryAttempt]](t, raw).Items) != 1 {
		t.Fatal(string(raw))
	}
	res, raw = f.request(t, "POST", "/v1/deliveries/"+id+"/redeliveries", "key-a", "redeliver", `{}`)
	expect(t, res, raw, 202)
	op := decode[core.Operation](t, raw)
	res, raw = f.request(t, "GET", "/v1/operations/"+op.ID, "key-a", "", nil)
	expect(t, res, raw, 200)
	if decode[core.Operation](t, raw).Kind != "redelivery" {
		t.Fatal(string(raw))
	}
	res, raw = f.request(t, "POST", "/v1/operations/"+op.ID+"/cancellations", "key-a", "cancel-operation", `{}`)
	expect(t, res, raw, 409)
	res, raw = f.request(t, "POST", "/v1/deliveries/"+id+"/redeliveries", "key-a", "redeliver", `{}`)
	expect(t, res, raw, 202)
	if decode[core.Operation](t, raw).ID != op.ID {
		t.Fatal("redelivery duplicated")
	}
}
