package config_test

import (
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
