package mysql_test

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
	"testing"
)

func TestMigrationInventoryIsReadOnlyAndExcludesSecrets(t *testing.T) {
	s, dsn := setup(t)
	p := userPrincipal("a", "private-user-identity")
	c, _, e := s.CreateConversation(ctx, p, core.CreateConversation{BindingID: "binding", AgentID: "agent", Metadata: map[string]json.RawMessage{"private": json.RawMessage(`"private-context-data"`)}}, "inventory-conversation")
	if e != nil {
		t.Fatal(e)
	}
	run, _, e := s.SubmitRun(ctx, p, c.ID, core.CreateRun{SourceRequestID: "inventory", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "private-message-text"}}}}, "inventory-run", cfg("a"))
	if e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	legacy := `{"id":"legacy","tenant_id":"a","subject_id":"service","purpose":"tenant_config","allowed_binding_ids":["binding"]}`
	digest := sha256.Sum256([]byte("private-access-key"))
	if _, e = db.Exec("INSERT INTO access_credentials(tenant_id,id,digest,data,private_value) VALUES('a','legacy',?,?,?)", digest[:], legacy, []byte("private-ciphertext")); e != nil {
		t.Fatal(e)
	}
	var before string
	if e = db.QueryRow("SELECT data FROM access_credentials WHERE id='legacy'").Scan(&before); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		inventory, e := s.MigrationInventory(ctx)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(inventory)
		if strings.Contains(string(raw), "private-") {
			t.Fatal("preflight exposed private payload")
		}
		if len(inventory.Credentials) != 1 || !inventory.Credentials[0].RequiresMigration || len(inventory.Runs) != 1 || inventory.Runs[0].Status != "queued" {
			t.Fatal("missing preflight identity/state facts", string(raw))
		}
	}
	after, e := s.GetRun(ctx, "a", run.ID)
	if e != nil || after.Status != "queued" || after.ID != run.ID {
		t.Fatal("inventory changed durable Run", e)
	}
	var raw string
	if e = db.QueryRow("SELECT data FROM access_credentials WHERE id='legacy'").Scan(&raw); e != nil || raw != before {
		t.Fatal("read-only preflight rewrote credential", e)
	}
}
