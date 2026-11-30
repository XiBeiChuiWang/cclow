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

func TestFeishuApplicationCannotSpanAITenants(t *testing.T) {
	var doc map[string]any
	json.Unmarshal([]byte(valid), &doc)
	first := doc["tenants"].([]any)[0].(map[string]any)
	first["bindings"] = []any{map[string]any{"id": "callback_a", "kind": "feishu", "agent_id": "agent_a", "feishu": map[string]any{"app_id": "same_app", "app_secret_env": "FEISHU_SECRET", "verification_token_env": "FEISHU_TOKEN", "group_policy": "all"}}}
	raw, _ := json.Marshal(first)
	var second map[string]any
	json.Unmarshal(raw, &second)
	second["id"] = "tenant_b"
	second["bindings"].([]any)[0].(map[string]any)["id"] = "callback_b"
	doc["tenants"] = []any{first, second}
	raw, _ = json.Marshal(doc)
	if _, e := load(t, string(raw)); e == nil {
		t.Fatal("same vendor identity accepted in different AI tenants")
	}
}

func TestFeishuWebsocketModeNeedsNoWebhookTokenAndPreservesLegacy(t *testing.T) {
	for _, mode := range []string{"websocket", "webhook", "", "invalid"} {
		var doc map[string]any
		json.Unmarshal([]byte(valid), &doc)
		tenant := doc["tenants"].([]any)[0].(map[string]any)
		f := map[string]any{"app_id": "app", "app_secret_env": "FEISHU_SECRET", "group_policy": "all"}
		if mode != "" {
			f["mode"] = mode
		}
		if mode == "webhook" || mode == "" {
			f["verification_token_env"] = "FEISHU_TOKEN"
		}
		tenant["bindings"] = []any{map[string]any{"id": "socket", "kind": "feishu", "agent_id": "agent_a", "feishu": f}}
		raw, _ := json.Marshal(doc)
		c, e := load(t, string(raw))
		if mode == "invalid" {
			if e == nil {
				t.Fatal("invalid transport accepted")
			}
			continue
		}
		if e != nil {
			t.Fatal(mode, e)
		}
		if c.Tenants[0].Bindings[0].Feishu.Mode != mode {
			t.Fatal("legacy transport normalized unexpectedly")
		}
	}
}
