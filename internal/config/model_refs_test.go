package config_test

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
	"testing"
)

func TestScopedModelRefsNeverFallBackByName(t *testing.T) {
	public := `"platform_models":[{"id":"model_a","protocol":"openai_chat","endpoint":"https://public.example/v1","model_id":"public-model","credential_ref":{"scope":"platform","id":"key"}}],`
	body := strings.Replace(valid, `"database":`, public+`"database":`, 1)
	for _, tc := range []struct{ ref, want string }{
		{`{"scope":"platform","id":"model_a"}`, "public-model"},
		{`{"scope":"project","id":"model_a"}`, "fixture-model"},
	} {
		raw := strings.Replace(body, `"model_profile_id":"model_a"`, `"model_ref":`+tc.ref, 1)
		cfg, err := config.Parse([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := cfg.Resolve("tenant_a", "binding_a", "")
		if err != nil || resolved.Model.ModelID != tc.want {
			t.Fatalf("model scope selected the wrong profile: %s %+v %v", tc.ref, resolved, err)
		}
	}
	for _, bad := range []string{`{"id":"model_a"}`, `{"scope":"unknown","id":"model_a"}`, `{"scope":"platform","id":"missing"}`} {
		raw := strings.Replace(body, `"model_profile_id":"model_a"`, `"model_ref":`+bad, 1)
		if _, err := config.Parse([]byte(raw)); err == nil {
			t.Fatalf("ambiguous/missing scoped model accepted: %s", bad)
		}
	}
}
func TestLegacyAgentReferencesSerializeAsExplicitProjectRefs(t *testing.T) {
	cfg, err := config.Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(cfg.Tenants[0].Agents[0])
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err = json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if _, legacy := body["model_profile_id"]; legacy {
		t.Fatal("legacy model ID survived new configuration writes")
	}
	var ref struct{ Scope, ID string }
	if err = json.Unmarshal(body["model_ref"], &ref); err != nil || ref.Scope != "project" || ref.ID != "model_a" {
		t.Fatalf("legacy reference was not migrated: %s %v", raw, err)
	}
}

func TestEmptyAgentSourcesAndCredentialGrantsSurviveSerialization(t *testing.T) {
	raw, e := json.Marshal(config.Agent{ID: "agent", ModelRef: &core.ModelRef{Scope: "project", ID: "m"}, MCPServerIDs: []string{}, KnowledgeSourceIDs: []string{}, ProcessToolIDs: []string{}})
	if e != nil {
		t.Fatal(e)
	}
	var agent config.Agent
	if e = json.Unmarshal(raw, &agent); e != nil {
		t.Fatal(e)
	}
	if agent.MCPServerIDs == nil || agent.KnowledgeSourceIDs == nil || agent.ProcessToolIDs == nil {
		t.Fatalf("disabled sources silently became all sources: %s", raw)
	}
	raw, e = json.Marshal(config.AccessKey{AllowedAgentIDs: []string{}})
	if e != nil {
		t.Fatal(e)
	}
	var k config.AccessKey
	json.Unmarshal(raw, &k)
	if k.AllowedAgentIDs == nil {
		t.Fatal("empty Agent grant widened during serialization")
	}
}
