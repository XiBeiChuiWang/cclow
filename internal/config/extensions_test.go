package config_test

import (
	"encoding/json"
	"testing"
)

func TestExtensionSelectionsAndValidation(t *testing.T) {
	makeBody := func(mutate func(map[string]any)) string {
		var v map[string]any
		json.Unmarshal([]byte(valid), &v)
		tenant := v["tenants"].([]any)[0].(map[string]any)
		tenant["mcp_servers"] = []any{map[string]any{"id": "docs", "transport": "http", "endpoint": "https://mcp.example.com/mcp", "bearer_token_env": "MCP_KEY", "allowed_tools": []string{"lookup"}}}
		tenant["knowledge_sources"] = []any{map[string]any{"id": "kb", "endpoint": "https://kb.example.com/search", "api_key_env": "KB_KEY", "source_ids": []string{"public"}}}
		if mutate != nil {
			mutate(tenant)
		}
		raw, _ := json.Marshal(v)
		return string(raw)
	}
	c, e := load(t, makeBody(nil))
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := c.Resolve("tenant_a", "binding_a", "")
	if e != nil || len(cfg.MCPServers) != 1 || len(cfg.KnowledgeSources) != 1 {
		t.Fatal(cfg, e)
	}
	c, e = load(t, makeBody(func(v map[string]any) {
		a := v["agents"].([]any)[0].(map[string]any)
		a["mcp_server_ids"] = []string{}
		a["knowledge_source_ids"] = []string{}
	}))
	if e != nil {
		t.Fatal(e)
	}
	cfg, e = c.Resolve("tenant_a", "binding_a", "")
	if e != nil || len(cfg.MCPServers) != 0 || len(cfg.KnowledgeSources) != 0 {
		t.Fatal("explicit empty selection ignored", cfg, e)
	}
	for _, mutate := range []func(map[string]any){
		func(v map[string]any) {
			v["agents"].([]any)[0].(map[string]any)["mcp_server_ids"] = []string{"missing"}
		},
		func(v map[string]any) { v["mcp_servers"].([]any)[0].(map[string]any)["transport"] = "host" },
		func(v map[string]any) { v["knowledge_sources"].([]any)[0].(map[string]any)["source_ids"] = []string{} },
		func(v map[string]any) { v["mcp_servers"].([]any)[0].(map[string]any)["bearer_token_env"] = "MODEL_KEY" },
	} {
		if _, e := load(t, makeBody(mutate)); e == nil {
			t.Fatal("invalid extension accepted")
		}
	}
}
