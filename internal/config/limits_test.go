package config_test

import (
	"encoding/json"
	"testing"
)

func TestPlatformLimitsAndCORSValidation(t *testing.T) {
	for _, bad := range []map[string]any{{"limits": map[string]any{"max_environment_memory_mib": -1}}, {"limits": map[string]any{"max_active_checks": 100000}}, {"cors_origins": []string{"*"}}, {"cors_origins": []string{"https://example.com/path"}}} {
		var doc map[string]any
		json.Unmarshal([]byte(valid), &doc)
		for k, v := range bad {
			doc[k] = v
		}
		raw, _ := json.Marshal(doc)
		if _, e := load(t, string(raw)); e == nil {
			t.Fatal("invalid deployment accepted", bad)
		}
	}
}
