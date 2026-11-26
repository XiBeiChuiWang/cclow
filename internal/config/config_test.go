package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/config"
)

const valid = `{"database":{"dsn_env":"TEST_DSN"},"tenants":[{"id":"tenant_a","models":[{"id":"model_a","protocol":"openai_chat","endpoint":"https://api.example.com/v1","api_key_env":"MODEL_KEY","model_id":"fixture-model"}],"agents":[{"id":"agent_a","model_profile_id":"model_a","system_prompt":"Answer concisely"}],"bindings":[{"id":"binding_a","kind":"api","agent_id":"agent_a"}]}],"access_keys":[{"tenant_id":"tenant_a","subject_id":"service_a","key_env":"APP_KEY"}]}`

func load(t *testing.T, body string) (*config.Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return config.Load(p)
}

func TestResolveIsTenantScopedAndContainsOnlySecretReferences(t *testing.T) {
	c, err := load(t, valid)
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Resolve("tenant_a", "binding_a", "")
	if err != nil {
		t.Fatal(err)
	}
	if a.Model.APIKeyEnv != "MODEL_KEY" || a.AgentID != "agent_a" || a.Version == "" {
		t.Fatalf("bad resolved config: %#v", a)
	}
	if _, err = c.Resolve("tenant_b", "binding_a", ""); err == nil {
		t.Fatal("cross-tenant binding accepted")
	}
	if c.MaxActive != 20 {
		t.Fatalf("max_active=%d", c.MaxActive)
	}
}

func TestResponsesModelConfiguration(t *testing.T) {
	body := strings.Replace(valid, `"protocol":"openai_chat"`, `"protocol":"openai_responses","parameters":{"reasoning":{"effort":"medium"}}`, 1)
	c, err := load(t, body)
	if err != nil {
		t.Fatal(err)
	}
	v, err := c.Resolve("tenant_a", "binding_a", "")
	if err != nil || v.Model.Protocol != "openai_responses" {
		t.Fatal(v, err)
	}
	for _, key := range []string{"input", "store", "previous_response_id", "conversation", "background", "max_output_tokens", "include"} {
		t.Run(key, func(t *testing.T) {
			bad := strings.Replace(body, `"parameters":{"reasoning":{"effort":"medium"}}`, `"parameters":{"`+key+`":true}`, 1)
			if _, err := load(t, bad); err == nil {
				t.Fatal("reserved Responses parameter accepted")
			}
		})
	}
}

func TestInvalidConfigRejected(t *testing.T) {
	for name, body := range map[string]string{
		"unknown field":         strings.Replace(valid, `"database":`, `"typo":true,"database":`, 1),
		"unknown model":         strings.Replace(valid, `"model_profile_id":"model_a"`, `"model_profile_id":"missing"`, 1),
		"unknown binding agent": strings.Replace(valid, `"agent_id":"agent_a"`, `"agent_id":"missing"`, 1),
		"empty model":           strings.Replace(valid, `"model_id":"fixture-model"`, `"model_id":""`, 1),
		"invalid endpoint":      strings.Replace(valid, `https://api.example.com/v1`, `file:///etc/passwd`, 1),
		"too many active":       strings.Replace(valid, `"database":`, `"max_active":100001,"database":`, 1),
		"unknown tenant key":    strings.Replace(valid, `"tenant_id":"tenant_a"`, `"tenant_id":"missing"`, 1),
		"second document":       valid + ` {}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := load(t, body); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}

func TestExecutionPolicyRejectsUnsafeSecretsAndResources(t *testing.T) {
	image := "python@sha256:" + strings.Repeat("a", 64)
	execution := `"execution":{"image":"` + image + `","network":"none","uid":1000},`
	base := strings.Replace(valid, `"id":"tenant_a",`, `"id":"tenant_a",`+execution, 1)
	cfg, e := load(t, base)
	if e != nil {
		t.Fatal(e)
	}
	resolved, e := cfg.Resolve("tenant_a", "binding_a", "")
	if e != nil || resolved.Execution == nil || resolved.Execution.MemoryMiB != 256 || resolved.Execution.TimeoutSeconds != 120 {
		t.Fatal("execution defaults", resolved, e)
	}
	for _, body := range []string{
		strings.Replace(base, image, "python:latest", 1),
		strings.Replace(base, `"network":"none"`, `"network":"host"`, 1),
		strings.Replace(base, `"uid":1000`, `"uid":-1`, 1),
		strings.Replace(base, `"uid":1000`, `"uid":1000,"memory_mib":1`, 1),
		strings.Replace(base, `"uid":1000`, `"uid":1000,"cli_env_refs":{"TOKEN":"MODEL_KEY"}`, 1),
		strings.Replace(base, `"uid":1000`, `"uid":1000,"cli_env_refs":{"TOKEN":"APP_KEY"}`, 1),
		strings.Replace(base, `"uid":1000`, `"uid":1000,"cli_mounts":{"lark":"../../other"}`, 1),
	} {
		if _, e := load(t, body); e == nil {
			t.Fatal("unsafe execution policy accepted", body)
		}
	}
}

func TestSkillSelectionIsPinnedDuringConfigurationResolve(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: reports\ndescription: reports method\n---\noriginal"), 0600); e != nil {
		t.Fatal(e)
	}
	var doc map[string]any
	if e := json.Unmarshal([]byte(valid), &doc); e != nil {
		t.Fatal(e)
	}
	doc["environment"] = map[string]string{"data_root": t.TempDir()}
	tenant := doc["tenants"].([]any)[0].(map[string]any)
	tenant["skills"] = []any{map[string]string{"path": dir}}
	raw, _ := json.Marshal(doc)
	cfg, e := load(t, string(raw))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = cfg.Resolve("tenant_a", "binding_a", ""); e == nil {
		t.Fatal("unprepared skill configuration resolved")
	}
	if e = cfg.PrepareSkills(); e != nil {
		t.Fatal(e)
	}
	old, e := cfg.Resolve("tenant_a", "binding_a", "")
	if e != nil || len(old.Skills) != 1 {
		t.Fatal(old, e)
	}
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: reports\ndescription: reports method\n---\nupdated"), 0600)
	next, e := cfg.Resolve("tenant_a", "binding_a", "")
	if e != nil || next.Skills[0].Version == old.Skills[0].Version || next.Version == old.Version {
		t.Fatal("new Run did not receive new Skill version", next, e)
	}
}

func TestInvalidContextBudgetAndSummaryModelRejected(t *testing.T) {
	validContext := strings.Replace(valid, `"id":"agent_a",`, `"id":"agent_a","context":{"trigger_ratio":0.75,"summary_tokens":1024},"summary_model_profile_id":"model_a",`, 1)
	cfg, e := load(t, validContext)
	if e != nil {
		t.Fatal("valid context configuration rejected", e)
	}
	resolved, e := cfg.Resolve("tenant_a", "binding_a", "")
	if e != nil || resolved.Context.TriggerRatio != .75 || resolved.SummaryModel == nil || resolved.SummaryModel.ID != "model_a" {
		t.Fatal("context policy not resolved", resolved, e)
	}

	for _, fragment := range []string{`"context":{"trigger_ratio":1.2},`, `"context":{"keep_recent_tokens":63000,"summary_tokens":4000},`, `"summary_model_profile_id":"missing",`} {
		body := strings.Replace(valid, `"id":"agent_a",`, `"id":"agent_a",`+fragment, 1)
		if _, e := load(t, body); e == nil {
			t.Fatal("invalid context policy accepted")
		}
	}
}

func TestCLIBindingSecretsCannotExposeDeploymentOrModelCredentials(t *testing.T) {
	image := "python@sha256:" + strings.Repeat("a", 64)
	base := strings.Replace(valid, `"id":"tenant_a",`, `"id":"tenant_a","environments":[{"id":"python","image":"`+image+`"}],"cli_bindings":[{"id":"lark","environment_id":"python","command":["/usr/local/bin/lark"],"env_refs":{"CLI_TOKEN":"CLI_KEY"}}],`, 1)
	base = strings.Replace(base, `"id":"agent_a",`, `"id":"agent_a","environment_id":"python","cli_binding_ids":["lark"],`, 1)
	if _, e := load(t, base); e != nil {
		t.Fatal(e)
	}
	for _, ref := range []string{"MODEL_KEY", "APP_KEY", "TEST_DSN", "MASTER", "PLATFORM"} {
		t.Run(ref, func(t *testing.T) {
			body := strings.Replace(base, `"database":`, `"master_key_env":"MASTER","platform_key_env":"PLATFORM","database":`, 1)
			body = strings.Replace(body, `"CLI_KEY"`, `"`+ref+`"`, 1)
			if _, e := load(t, body); e == nil {
				t.Fatal("CLI binding exposed reserved credential", ref)
			}
		})
	}
}
