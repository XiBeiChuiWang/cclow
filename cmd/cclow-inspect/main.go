// cclow-inspect performs a read-only preflight without starting workers or migrations.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"os"
	"time"
)

func main() {
	ref := flag.String("dsn-env", "CCLOW_MYSQL_DSN", "existing database DSN environment reference")
	flag.Parse()
	dsn := os.Getenv(*ref)
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "database environment reference is unset")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, e := storemysql.Open(ctx, dsn)
	if e != nil {
		fmt.Fprintln(os.Stderr, "database connection failed")
		os.Exit(1)
	}
	defer s.Close()
	inventory, e := s.MigrationInventory(ctx)
	if e != nil {
		fmt.Fprintln(os.Stderr, "inventory failed; verify the existing schema and database access")
		os.Exit(1)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if e = encoder.Encode(inventory); e != nil {
		os.Exit(1)
	}
}
