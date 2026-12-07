package mysql

import (
	"errors"
	"os"
	"strings"
	"testing"

	driver "github.com/go-sql-driver/mysql"
)

// TestConfiguredTestDatabase is also the shell runner's preflight. It never dials.
func TestConfiguredTestDatabase(t *testing.T) {
	integrationTestDSN(t)
}

func integrationTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("AGENT_MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("set AGENT_MYSQL_TEST_DSN to run the MySQL integration tests")
	}
	if err := validateIntegrationTestDSN(dsn, os.Getenv("AGENT_MYSQL_DSN")); err != nil {
		t.Fatal(err)
	}
	return dsn
}

func validateIntegrationTestDSN(testDSN, servingDSN string) error {
	test, err := driver.ParseDSN(testDSN)
	if err != nil {
		return errors.New("AGENT_MYSQL_TEST_DSN is not a valid MySQL DSN")
	}
	if !strings.HasSuffix(strings.ToLower(test.DBName), "_test") || len(test.DBName) == len("_test") {
		return errors.New("AGENT_MYSQL_TEST_DSN must select a dedicated database with a name ending in _test")
	}
	if servingDSN == "" {
		return nil
	}
	serving, err := driver.ParseDSN(servingDSN)
	if err != nil {
		return errors.New("AGENT_MYSQL_DSN is invalid; cannot check test database separation")
	}
	if strings.EqualFold(test.DBName, serving.DBName) {
		return errors.New("AGENT_MYSQL_TEST_DSN and AGENT_MYSQL_DSN must select differently named databases")
	}
	return nil
}

func TestIntegrationTestDSNRejectsServingDatabase(t *testing.T) {
	for _, tc := range []struct {
		name, testDSN, servingDSN string
	}{
		{"no database", "fixture@tcp(localhost:3306)/", ""},
		{"serving database", "fixture@tcp(localhost:3306)/agentcore", ""},
		{"same schema with different DSN options", "fixture@tcp(127.0.0.1:3306)/agentcore_test?loc=UTC", "service@tcp(localhost:3306)/AgentCore_test"},
		{"malformed test DSN", "invalid-fixture", ""},
		{"malformed serving DSN", "fixture@tcp(localhost:3306)/agentcore_test", "invalid-fixture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateIntegrationTestDSN(tc.testDSN, tc.servingDSN); err == nil {
				t.Fatal("unsafe DSN was accepted")
			}
		})
	}
	if err := validateIntegrationTestDSN("fixture@tcp(localhost:3306)/agentcore_test", "service@tcp(localhost:3306)/agentcore"); err != nil {
		t.Fatal(err)
	}
}
