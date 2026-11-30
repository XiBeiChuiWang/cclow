package mysql_test

import (
	"database/sql"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
	"testing"
	"time"
)

func userPrincipal(tenant, user string) core.Principal {
	p := principal(tenant)
	p.UserID = &user
	return p
}

func TestExternalContextOwnerNamespace(t *testing.T) {
	s, _ := setup(t)
	a, b := userPrincipal("tenant_a", "alice"), userPrincipal("tenant_a", "bob")
	cmd := core.CreateConversation{BindingID: "binding", AgentID: "agent", ExternalContextKey: "same-business-context"}
	first, _, err := s.CreateConversation(ctx, a, cmd, "same-request-key")
	if err != nil {
		t.Fatal(err)
	}
	second, replayed, err := s.CreateConversation(ctx, b, cmd, "same-request-key")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID || replayed {
		t.Fatal("different users shared a conversation or idempotent response")
	}
	again, replayed, err := s.CreateConversation(ctx, a, cmd, "another-request-key")
	if err != nil || !replayed || again.ID != first.ID {
		t.Fatalf("same user's external context was not stable: %+v %v %v", again, replayed, err)
	}
	service, _, err := s.CreateConversation(ctx, principal("tenant_a"), cmd, "same-request-key")
	if err != nil || service.ID == first.ID || service.ID == second.ID {
		t.Fatalf("service context shared user ownership: %+v %v", service, err)
	}
}

func TestUserOwnershipAcrossCachesAndFiles(t *testing.T) {
	s, _ := setup(t)
	a, b := userPrincipal("tenant_a", "alice"), userPrincipal("tenant_a", "bob")
	conv, _, err := s.CreateConversation(ctx, a, core.CreateConversation{BindingID: "binding", AgentID: "agent"}, "conversation")
	if err != nil {
		t.Fatal(err)
	}
	cmd := core.CreateRun{SourceRequestID: "first-input", Input: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "private"}}}}
	run, _, err := s.SubmitRun(ctx, a, conv.ID, cmd, "submit", cfg("tenant_a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.SubmitRun(ctx, b, conv.ID, cmd, "submit", cfg("tenant_a")); core.AsError(err).HTTPStatus != 404 {
		t.Fatalf("another user read cached Run %s: %v", run.ID, err)
	}
	if _, _, err = s.RequestCancel(ctx, b, run.ID, "cancel"); core.AsError(err).HTTPStatus != 404 {
		t.Fatalf("another user canceled private Run: %v", err)
	}
	f, _, err := s.RegisterInputFile(ctx, a, core.InputFile{ID: "private-file", Filename: "private.txt", ContentID: "blob", Size: 1, BindingID: "binding", AgentID: "agent"}, "upload")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetInputFile(ctx, b, f.ID, false); core.AsError(err).HTTPStatus != 404 {
		t.Fatalf("binding association shared private file: %v", err)
	}
	if _, err = s.GetInputFile(ctx, principal("tenant_a"), f.ID, false); core.AsError(err).HTTPStatus != 404 {
		t.Fatalf("service identity inherited private file: %v", err)
	}
	cmd.SourceRequestID = "attach"
	cmd.Input.Content = []core.ContentBlock{{Type: "file_ref", FileID: f.ID}}
	other, _, err := s.CreateConversation(ctx, b, core.CreateConversation{BindingID: "binding", AgentID: "agent"}, "bob-conversation")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.SubmitRun(ctx, b, other.ID, cmd, "attach", cfg("tenant_a")); core.AsError(err).HTTPStatus != 404 {
		t.Fatalf("another user attached private file: %v", err)
	}
}

func TestUserOwnershipSQLListsAndCursorCannotCrossIdentity(t *testing.T) {
	s, _ := setup(t)
	a, b := userPrincipal("tenant_a", "alice"), userPrincipal("tenant_a", "bob")
	for i, p := range []core.Principal{a, b, a} {
		_, _, err := s.CreateConversation(ctx, p, core.CreateConversation{BindingID: "binding", AgentID: "agent"}, fmt.Sprintf("create-%d", i))
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := s.ListConversations(ctx, "tenant_a", core.ListOptions{Limit: 1, Principal: &a})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || !page.HasMore || page.Items[0].CreatedBy.UserID == nil || *page.Items[0].CreatedBy.UserID != "alice" {
		t.Fatalf("list pagination or ownership was applied after selection: %+v", page)
	}
	next, err := s.ListConversations(ctx, "tenant_a", core.ListOptions{Limit: 1, Principal: &a, Cursor: page.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Items) != 1 || next.HasMore || next.Items[0].CreatedBy.UserID == nil || *next.Items[0].CreatedBy.UserID != "alice" {
		t.Fatalf("another user's item entered the page: %+v", next)
	}
	if _, err = s.ListConversations(ctx, "tenant_a", core.ListOptions{Principal: &b, Cursor: page.NextCursor}); core.AsError(err).HTTPStatus != 400 {
		t.Fatalf("cursor crossed user identity: %v", err)
	}
	service, err := s.ListConversations(ctx, "tenant_a", core.ListOptions{Principal: ptrPrincipal(principal("tenant_a"))})
	if err != nil || len(service.Items) != 0 {
		t.Fatalf("service list inherited user resources: %+v %v", service, err)
	}
	admin := core.Principal{TenantID: "tenant_a", SubjectType: "admin", SubjectID: "admin"}
	all, err := s.ListConversations(ctx, "tenant_a", core.ListOptions{Principal: &admin})
	if err != nil || len(all.Items) != 3 {
		t.Fatalf("administrator could not observe production: %+v %v", all, err)
	}
}
func ptrPrincipal(p core.Principal) *core.Principal { return &p }

func TestLegacyOwnershipMigrationDoesNotRerunWork(t *testing.T) {
	s, dsn := setup(t)
	p := principal("tenant_a")
	cmd := core.CreateConversation{BindingID: "binding", AgentID: "agent", ExternalContextKey: "legacy-context"}
	conv, _, err := s.CreateConversation(ctx, p, cmd, "create")
	if err != nil {
		t.Fatal(err)
	}
	run := submit(t, s, conv, "legacy input", "legacy-source")
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec("UPDATE conversations SET data=JSON_REMOVE(data,'$.access','$.purpose'),external_hash=UNHEX(SHA2(?,256)) WHERE tenant_id=? AND id=?", cmd.ExternalContextKey, p.TenantID, conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	found, replayed, err := s.CreateConversation(ctx, p, cmd, "after-migration")
	if err != nil || !replayed || found.ID != conv.ID {
		t.Fatalf("legacy context identity changed: %+v %v %v", found, replayed, err)
	}
	existing, err := s.GetRun(ctx, p.TenantID, run.ID)
	if err != nil || existing.Status != "queued" || existing.SourceRequestID != "legacy-source" {
		t.Fatalf("migration changed existing work: %+v %v", existing, err)
	}
	var total int
	if err = db.QueryRow("SELECT COUNT(*) FROM runs WHERE tenant_id=?", p.TenantID).Scan(&total); err != nil || total != 1 {
		t.Fatalf("migration replayed a Run: %d %v", total, err)
	}
}

func TestLegacyUnresolvedContextFailsClosed(t *testing.T) {
	s, dsn := setup(t)
	p := principal("tenant_a")
	cmd := core.CreateConversation{BindingID: "binding", AgentID: "agent", ExternalContextKey: "unresolved"}
	conv, _, err := s.CreateConversation(ctx, p, cmd, "create")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec("UPDATE conversations SET data=JSON_REMOVE(data,'$.access','$.purpose','$.created_by'),external_hash=UNHEX(SHA2(?,256)) WHERE tenant_id=? AND id=?", cmd.ExternalContextKey, p.TenantID, conv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.CreateConversation(ctx, p, cmd, "new-key"); core.AsError(err).HTTPStatus != 409 {
		t.Fatalf("unresolved context was replaced by a fresh business context: %v", err)
	}
}

func TestLegacyScheduleScopeMigration(t *testing.T) {
	s, dsn := setup(t)
	p := principal("tenant_a")
	at := time.Now().UTC()
	def := scheduleDefinition()
	created, _, err := s.CreateSchedule(ctx, p, def, "create", cfg("tenant_a"), false, at)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec("UPDATE schedules SET data=JSON_SET(data,'$._scope',CAST(? AS JSON)) WHERE tenant_id=? AND id=?", `{"allowed_agent_ids":["agent"],"allowed_binding_ids":[]}`, p.TenantID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	migrated, err := s.GetSchedule(ctx, p, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if migrated.Enabled {
		t.Fatal("legacy schedule with denied fixed target remained enabled")
	}
	var legacyScope sql.NullString
	if err = db.QueryRow("SELECT JSON_EXTRACT(data,'$._scope') FROM schedules WHERE tenant_id=? AND id=?", p.TenantID, created.ID).Scan(&legacyScope); err != nil {
		t.Fatal(err)
	}
	if legacyScope.Valid {
		t.Fatal("new schedule record still saves credential Binding scope")
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	migrated, err = s.GetSchedule(ctx, p, created.ID)
	if err != nil || migrated.Enabled {
		t.Fatal("repeated migration resumed an invalid schedule", err)
	}
}

func TestOwnedUnboundFileRemainsVisibleWithAgentGrant(t *testing.T) {
	s, _ := setup(t)
	p := userPrincipal("tenant_a", "alice")
	p.AllowedAgentIDs = []string{"agent"}
	f, _, err := s.RegisterInputFile(ctx, p, core.InputFile{ID: "unbound", Filename: "report.txt", ContentID: "blob", Size: 1}, "upload")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetInputFile(ctx, p, f.ID, false); err != nil {
		t.Fatal(err)
	}
	page, err := s.ListInputFiles(ctx, p, core.ListOptions{}, false)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != f.ID {
		t.Fatalf("own unbound upload disappeared from file list: %+v %v", page, err)
	}
}

func TestLegacyMigrationPreservesDeliveryIdentityAndPayload(t *testing.T) {
	s, dsn := setup(t)
	c := conversation(t, s, "a", "")
	run := submitDelivery(t, s, c, "migration output")
	claim, e := s.Claim(ctx, "worker", time.Second)
	if e != nil || claim == nil {
		t.Fatal(claim, e)
	}
	if _, e = s.Admit(ctx, claim.Lease); e != nil {
		t.Fatal(e)
	}
	attempt, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, claim.Lease, attempt, core.ModelResponse{Text: "preserved answer", FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	before, e := s.ListDeliveries(ctx, "a", core.ListOptions{RunID: run.ID})
	if e != nil || len(before.Items) != 1 {
		t.Fatal(before, e)
	}
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("UPDATE conversations SET data=JSON_REMOVE(data,'$.access','$.purpose') WHERE tenant_id=? AND id=?", "a", c.ID); e != nil {
		t.Fatal(e)
	}
	for range 2 {
		if e = s.Migrate(ctx); e != nil {
			t.Fatal(e)
		}
	}
	after, e := s.ListDeliveries(ctx, "a", core.ListOptions{RunID: run.ID})
	if e != nil || len(after.Items) != 1 || after.Items[0].ID != before.Items[0].ID || after.Items[0].Status != before.Items[0].Status {
		t.Fatal("migration changed Delivery", before, after, e)
	}
	first, e := s.ClaimDelivery(ctx, "sender", time.Second)
	if e != nil || first == nil || first.Delivery.ID != before.Items[0].ID || !strings.Contains(string(first.Payload), "preserved answer") {
		t.Fatal("migration changed outbox event", first, e)
	}
}
