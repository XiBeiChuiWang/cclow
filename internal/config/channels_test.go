package config_test

import (
	"encoding/json"
	"testing"
)

func TestChannelTargetScopeAndValidation(t *testing.T) {
	makeBody := func(mutate func(map[string]any)) string {
		var doc map[string]any
		json.Unmarshal([]byte(valid), &doc)
		t := doc["tenants"].([]any)[0].(map[string]any)
		t["webhook_endpoints"] = []any{map[string]any{"id": "out", "url": "https://callback.example.com/events", "signing_key_id": "key1", "signing_key_env": "OUTBOUND_KEY"}}
		b := t["bindings"].([]any)[0].(map[string]any)
		b["allowed_output_ids"] = []string{"out"}
		b["default_output_id"] = "out"
		if mutate != nil {
			mutate(t)
		}
		raw, _ := json.Marshal(doc)
		return string(raw)
	}
	c, e := load(t, makeBody(nil))
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := c.Resolve("tenant_a", "binding_a", "")
	if e != nil || len(cfg.Outputs) != 1 {
		t.Fatal(cfg, e)
	}
	target, e := cfg.ResolveDelivery("", nil)
	if e != nil || target.Webhook.ID != "out" {
		t.Fatal(target, e)
	}
	if _, e = cfg.ResolveDelivery("unregistered", nil); e == nil {
		t.Fatal("unregistered output allowed")
	}
	for _, mutate := range []func(map[string]any){
		func(v map[string]any) {
			v["webhook_endpoints"].([]any)[0].(map[string]any)["url"] = "https://user:password@callback.example.com"
		},
		func(v map[string]any) {
			v["webhook_endpoints"].([]any)[0].(map[string]any)["signing_key_env"] = "MODEL_KEY"
		},
		func(v map[string]any) {
			v["bindings"].([]any)[0].(map[string]any)["allowed_output_ids"] = []string{"missing"}
		},
		func(v map[string]any) {
			b := v["bindings"].([]any)[0].(map[string]any)
			b["kind"] = "webhook"
			b["webhook"] = map[string]any{"keys": map[string]string{}}
		},
	} {
		if _, e := load(t, makeBody(mutate)); e == nil {
			t.Fatal("invalid channel config accepted")
		}
	}
}
