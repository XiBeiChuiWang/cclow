package config_test

import (
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"testing"
)

func TestAdminOnlyConfigurationAndAliasConflict(t *testing.T) {
	for _, raw := range []string{
		`{"database":{"dsn_env":"DSN"},"admin_key_env":"ADMIN"}`,
		`{"database":{"dsn_env":"DSN"},"platform_key_env":"ADMIN"}`,
		`{"database":{"dsn_env":"DSN"},"admin_key_env":"ADMIN","platform_key_env":"ADMIN"}`,
	} {
		if _, err := config.Parse([]byte(raw)); err != nil {
			t.Fatalf("valid admin-only configuration rejected: %v", err)
		}
	}
	if _, err := config.Parse([]byte(`{"database":{"dsn_env":"DSN"},"admin_key_env":"ADMIN","platform_key_env":"OTHER"}`)); err == nil {
		t.Fatal("conflicting administrator references accepted")
	}
	if _, err := config.Parse([]byte(`{"database":{"dsn_env":"DSN"}}`)); err == nil {
		t.Fatal("startup without any credential accepted")
	}
}
