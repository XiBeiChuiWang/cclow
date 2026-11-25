package testutil

import (
	"database/sql"
	"os"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	driver "github.com/go-sql-driver/mysql"
)

// MySQLDSN creates one isolated real schema per test. It never drops an existing schema.
func MySQLDSN(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("CCLOW_TEST_MYSQL_DSN")
	if raw == "" {
		t.Skip("real MySQL integration requires CCLOW_TEST_MYSQL_DSN")
	}
	cfg, err := driver.ParseDSN(raw)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ParseTime = true
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	name := core.NewID("cclow_test")
	if _, err = admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE `" + name + "`"); err != nil {
			t.Errorf("drop task-owned test schema: %v", err)
		}
	})
	cfg.DBName = name
	return cfg.FormatDSN()
}
