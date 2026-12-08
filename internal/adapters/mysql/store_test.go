package mysql

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func openTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	dsn := integrationTestDSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	store, err := Open(ctx, dsn)
	check(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store, ctx
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, err, expected error) {
	t.Helper()
	if !errors.Is(err, expected) {
		t.Fatalf("got %v, want %v", err, expected)
	}
}

func fixture(t *testing.T, store *Store, ctx context.Context) domain.Principal {
	t.Helper()
	var id [12]byte
	_, err := rand.Read(id[:])
	check(t, err)
	tenant := "test_" + hex.EncodeToString(id[:])
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, table := range []string{"delivery_attempts", "deliveries", "schedule_firings", "schedules", "project_user_identities", "project_users",
			"channel_contexts", "inbox", "resolutions", "summaries", "conversation_events", "messages", "idempotency_keys", "runs",
			"conversations", "app_credentials", "cli_account_credentials", "resource_revisions", "resources", "audit_log"} {
			if _, err := store.db.ExecContext(cleanup, "DELETE FROM "+table+" WHERE tenant_id=?", tenant); err != nil {
				t.Error(err)
			}
		}
		for _, table := range []string{"resource_revisions", "resources"} {
			if _, err := store.db.ExecContext(cleanup, "DELETE FROM "+table+" WHERE tenant_id='' AND kind='tenant' AND id=?", tenant); err != nil {
				t.Error(err)
			}
		}
	})
	_, err = store.PutResource(ctx, domain.Resource{Kind: "tenant", ID: tenant, Enabled: true}, 0)
	check(t, err)
	_, err = store.PutResource(ctx, domain.Resource{Tenant: tenant, Kind: "agent", ID: "agent", Enabled: true, Data: json.RawMessage(`{"prompt":"original"}`)}, 0)
	check(t, err)
	return domain.Principal{Tenant: tenant, App: "app", User: "alice"}
}

func create(t *testing.T, store *Store, ctx context.Context, p domain.Principal, external string) domain.Conversation {
	t.Helper()
	conv, _, err := store.CreateConversation(ctx, p, "agent", external, "create-"+external)
	check(t, err)
	return conv
}

func submit(t *testing.T, store *Store, ctx context.Context, p domain.Principal, conv domain.Conversation, key, input string) domain.Run {
	t.Helper()
	run, err := store.Submit(ctx, p, conv.ID, domain.Input{Text: input}, "message", key, nil)
	check(t, err)
	return run
}

func claim(t *testing.T, store *Store, ctx context.Context, owner string, expected domain.Run) (domain.Lease, domain.Run) {
	t.Helper()
	lease, run, err := store.Claim(ctx, owner, time.Minute)
	check(t, err)
	if run.ID != expected.ID || lease.RunID != expected.ID {
		t.Fatalf("claimed run %s, want %s", run.ID, expected.ID)
	}
	return lease, run
}

func TestCatalogReopenPreservesKeysAndImmutableRevisions(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	original, err := store.GetResource(ctx, p.Tenant, "agent", "agent", 0)
	check(t, err)
	agent := original
	agent.Data = json.RawMessage(`{"prompt":"updated"}`)
	updated, err := store.PutResource(ctx, agent, original.Version)
	check(t, err)
	if updated.Version != original.Version+1 {
		t.Fatalf("versions got %d, %d", original.Version, updated.Version)
	}
	_, err = store.PutResource(ctx, agent, original.Version)
	expect(t, err, domain.ErrConflict)
	key, err := store.NewKey(ctx, p.Tenant, p.App)
	check(t, err)
	replacement, err := store.NewKey(ctx, p.Tenant, p.App)
	check(t, err)
	reopened, err := Open(ctx, os.Getenv("AGENT_MYSQL_TEST_DSN"))
	check(t, err)
	defer reopened.Close()
	check(t, reopened.PingContext(ctx))
	who, err := reopened.Authenticate(ctx, key)
	check(t, err)
	if who.Tenant != p.Tenant || who.App != p.App || who.User != "" {
		t.Fatalf("wrong principal %#v", who)
	}
	ids, err := reopened.Keys(ctx, p.Tenant)
	check(t, err)
	if len(ids) != 2 || ids[0] == key || ids[1] == key {
		t.Fatalf("incorrect key identifiers: %d", len(ids))
	}
	keys, err := reopened.ListKeys(ctx, p.Tenant)
	check(t, err)
	if len(keys) != 2 {
		t.Fatalf("missing active key metadata")
	}
	for _, entry := range keys {
		if entry.App != p.App || entry.CreatedAt.IsZero() || !strings.HasPrefix(entry.ID, "key_") {
			t.Fatalf("incorrect credential metadata: %#v", entry)
		}
	}
	historical, err := reopened.GetResource(ctx, p.Tenant, "agent", "agent", original.Version)
	check(t, err)
	var config map[string]string
	check(t, json.Unmarshal(historical.Data, &config))
	if config["prompt"] != "original" {
		t.Fatalf("old version changed: %s", historical.Data)
	}
	// Revoking one key leaves the application principal and its replacement intact.
	keyID, _, _ := strings.Cut(key, ".")
	check(t, reopened.RevokeKey(ctx, p.Tenant, keyID))
	_, err = reopened.Authenticate(ctx, key)
	expect(t, err, domain.ErrUnauthorized)
	replaced, err := reopened.Authenticate(ctx, replacement)
	check(t, err)
	if replaced != who {
		t.Fatalf("key rotation changed the principal: %#v => %#v", who, replaced)
	}

	tenant, err := reopened.GetResource(ctx, "", "tenant", p.Tenant, 0)
	check(t, err)
	t.Cleanup(func() {
		_, err := store.db.ExecContext(context.Background(), "DELETE FROM resource_revisions WHERE tenant_id='' AND kind='tenant' AND id=?", p.Tenant)
		check(t, err)
		_, err = store.db.ExecContext(context.Background(), "DELETE FROM resources WHERE tenant_id='' AND kind='tenant' AND id=?", p.Tenant)
		check(t, err)
	})
	tenant.Enabled = false
	_, err = reopened.PutResource(ctx, tenant, tenant.Version)
	check(t, err)
	_, err = reopened.Authenticate(ctx, replacement)
	expect(t, err, domain.ErrUnauthorized)
	check(t, reopened.Audit(ctx, "admin", p.Tenant, "tenant:"+p.Tenant, "disabled"))
	var actor, target, action string
	err = reopened.db.QueryRowContext(ctx, "SELECT actor,target,action FROM audit_log WHERE tenant_id=?", p.Tenant).Scan(&actor, &target, &action)
	check(t, err)
	if actor != "admin" || target != "tenant:"+p.Tenant || action != "disabled" {
		t.Fatalf("incorrect audit entry: %q %q %q", actor, target, action)
	}
}

func TestConcurrentDedupAndTenantUserIsolation(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	otherTenant := fixture(t, store, ctx)
	otherUser := p
	otherUser.User = "bob"
	otherApp := p
	otherApp.App = "other-app"
	conv := create(t, store, ctx, p, "shared-external-key")
	const requests = 12
	type response struct {
		run domain.Run
		err error
	}
	replies := make(chan response, requests)
	start := make(chan struct{})
	var group sync.WaitGroup
	for range requests {
		group.Go(func() {
			<-start
			run, err := store.Submit(ctx, p, conv.ID, domain.Input{Text: "keep this"}, "message", "retry-key", nil)
			replies <- response{run, err}
		})
	}
	close(start)
	group.Wait()
	close(replies)
	id := ""
	for reply := range replies {
		check(t, reply.err)
		if id == "" {
			id = reply.run.ID
		}
		if reply.run.ID != id || reply.run.Status != "queued" {
			t.Fatalf("unexpected accepted run %#v", reply.run)
		}
	}
	runs, err := store.ListRuns(ctx, p.Tenant, 100)
	check(t, err)
	if len(runs) != 1 {
		t.Fatalf("stored %d runs", len(runs))
	}
	_, err = store.Submit(ctx, p, conv.ID, domain.Input{Text: "different"}, "message", "retry-key", nil)
	expect(t, err, domain.ErrConflict)
	events, err := store.Events(ctx, p, conv.ID, 0, 20)
	check(t, err)
	if len(events) != 1 || events[0].RunID != id {
		t.Fatalf("unexpected enqueue events %#v", events)
	}
	for _, caller := range []domain.Principal{otherTenant, otherUser, otherApp, {Tenant: p.Tenant, App: p.App}} {
		_, err := store.GetConversation(ctx, caller, conv.ID)
		expect(t, err, domain.ErrNotFound)
		_, err = store.GetRun(ctx, caller, id)
		expect(t, err, domain.ErrNotFound)
		_, err = store.Cancel(ctx, caller, id)
		expect(t, err, domain.ErrNotFound)
		_, err = store.Events(ctx, caller, conv.ID, 0, 20)
		expect(t, err, domain.ErrNotFound)
		_, err = store.Messages(ctx, caller, conv.ID, 0, 20)
		expect(t, err, domain.ErrNotFound)
	}
	if create(t, store, ctx, otherUser, "shared-external-key").ID == conv.ID {
		t.Fatal("external key crossed user boundary")
	}
}

func TestFIFOLeaseFencingAndAtomicCompletion(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conv := create(t, store, ctx, p, "fifo")
	a := submit(t, store, ctx, p, conv, "a", "first")
	b := submit(t, store, ctx, p, conv, "b", "second")
	old, run, err := store.Claim(ctx, "worker", time.Minute)
	check(t, err)
	if run.ID != a.ID {
		t.Fatalf("expected first run, got %s", run.ID)
	}

	other := create(t, store, ctx, p, "other")
	c := submit(t, store, ctx, p, other, "c", "concurrent")
	_, _ = claim(t, store, ctx, "other", c)
	_, _, err = store.Claim(ctx, "busy", time.Minute)
	expect(t, err, domain.ErrNotFound)
	messages, _, err := store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if len(messages) != 1 || messages[0].Text != "first" {
		t.Fatalf("queue leaked into history: %#v", messages)
	}
	_, err = store.db.ExecContext(ctx, "UPDATE conversations SET lease_expires_at=UTC_TIMESTAMP(6) WHERE tenant_id=? AND id=?", p.Tenant, conv.ID)
	check(t, err)
	_, err = store.Step(ctx, old, run, nil, nil, nil)
	expect(t, err, domain.ErrLease)
	next, current := claim(t, store, ctx, "worker", a)
	if next.Epoch <= old.Epoch || current.UserMessageID != run.UserMessageID {
		t.Fatalf("bad takeover: %#v %#v", next, current)
	}
	expect(t, store.Renew(ctx, old, time.Minute), domain.ErrLease)
	_, err = store.Step(ctx, old, run, nil, nil, nil)
	expect(t, err, domain.ErrLease)
	current.Status = "succeeded"
	current.Result = &domain.Message{ID: "answer-fifo", Role: "assistant", Text: "done"}
	_, err = store.Step(ctx, next, current, []domain.Message{*current.Result}, []domain.Event{{Type: "break", Data: make(chan int)}}, nil)
	if err == nil {
		t.Fatal("invalid event committed")
	}
	persisted, err := store.GetRun(ctx, p, a.ID)
	check(t, err)
	messages, _, err = store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if persisted.Status != "running" || len(messages) != 1 {
		t.Fatalf("partial completion: %#v %#v", persisted, messages)
	}
	fake := current
	fake.Result = &domain.Message{ID: "uncommitted", Seq: 99, RunID: a.ID, Role: "assistant", Text: "must not escape"}
	_, err = store.Step(ctx, next, fake, nil, nil, nil)
	expect(t, err, domain.ErrInvalid)
	final, err := store.Step(ctx, next, current, []domain.Message{*current.Result}, nil, nil)
	check(t, err)
	if final.Result == nil || final.Result.Seq != 2 || final.Status != "succeeded" {
		t.Fatalf("bad result %#v", final)
	}
	events, err := store.Events(ctx, p, conv.ID, 0, 20)
	check(t, err)
	if len(events) < 2 || events[len(events)-2].Type != "message.committed" || events[len(events)-1].Type != "run.status_changed" {
		t.Fatalf("completion events %#v", events)
	}
	_, _ = claim(t, store, ctx, "next", b)
}

func TestCancellationAndUnknownResolutionHoldQueue(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conv := create(t, store, ctx, p, "resolution")
	a := submit(t, store, ctx, p, conv, "a", "one")
	b := submit(t, store, ctx, p, conv, "b", "two")
	c := submit(t, store, ctx, p, conv, "c", "three")
	queued, err := store.Cancel(ctx, p, b.ID)
	check(t, err)
	if queued.Status != "canceled" || queued.UserMessageID != "" {
		t.Fatalf("bad queued cancel %#v", queued)
	}
	lease, run := claim(t, store, ctx, "worker", a)
	run.Tools = []domain.ToolCall{{ID: "call-1", Name: "external", Arguments: json.RawMessage(`{}`), State: "unknown"}}
	run.Status = "needs_attention"
	paused, err := store.Step(ctx, lease, run, nil, nil, nil)
	check(t, err)
	if paused.PausedAt == nil || paused.DeadlineAt == nil {
		t.Fatal("pause timestamp or run deadline missing")
	}
	_, _, err = store.Claim(ctx, "worker", time.Minute)
	expect(t, err, domain.ErrNotFound)
	resolution := domain.Resolution{Outcome: "succeeded", Reason: "private provider evidence", Result: "verified result", Actor: "admin"}
	resolved, err := store.Resolve(ctx, p.Tenant, a.ID, "call-1", resolution)
	check(t, err)
	if resolved.Tools[0].State != "succeeded" || resolved.Tools[0].Result != resolution.Result {
		t.Fatalf("missing resolved tool %#v", resolved.Tools)
	}

	record, err := store.LookupResolution(ctx, p.Tenant, a.ID, "call-1")
	check(t, err)
	if record != resolution {
		t.Fatalf("lost audit evidence: %#v", record)
	}
	history, _, err := store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if history[len(history)-1].Text != resolution.Result {
		t.Fatalf("tool history disclosed private evidence")
	}
	events, err := store.Events(ctx, p, conv.ID, 0, 100)
	check(t, err)
	raw, err := json.Marshal(events)
	check(t, err)
	if strings.Contains(string(raw), resolution.Reason) || strings.Contains(string(raw), resolution.Actor) {
		t.Fatal("runtime events exposed private administrative metadata")
	}

	duplicate, err := store.Resolve(ctx, p.Tenant, a.ID, "call-1", resolution)
	check(t, err)
	if resolved.DeadlineAt == nil || !resolved.DeadlineAt.Equal(*paused.DeadlineAt) {
		t.Fatalf("resolution changed the base execution deadline")
	}
	if duplicate.Version != resolved.Version {
		t.Fatalf("resolution was applied twice: %d -> %d", resolved.Version, duplicate.Version)
	}
	resolution.Result = "changed result"
	_, err = store.Resolve(ctx, p.Tenant, a.ID, "call-1", resolution)
	expect(t, err, domain.ErrConflict)
	if !domain.Terminal(resolved.Status) {
		resumed, current := claim(t, store, ctx, "resume", a)
		current.Status = "canceled"
		_, err = store.Step(ctx, resumed, current, nil, nil, nil)
		check(t, err)
	}
	_, _ = claim(t, store, ctx, "next", c)
}

func TestCancelPausedRunReleasesQueueWithoutResolvingTool(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conversation := create(t, store, ctx, p, "paused-cancel")
	first := submit(t, store, ctx, p, conversation, "first", "first request")
	second := submit(t, store, ctx, p, conversation, "second", "second request")
	lease, paused := claim(t, store, ctx, "worker", first)
	paused.Status = "needs_attention"
	paused.Tools = []domain.ToolCall{
		{ID: "unknown", Name: "external", State: "unknown", Result: "connection ended before confirmation"},
		{ID: "next", Name: "external", State: "pending"},
	}
	_, err := store.Step(ctx, lease, paused, nil, nil, nil)
	check(t, err)
	_, _, err = store.Claim(ctx, "blocked", time.Minute)
	expect(t, err, domain.ErrNotFound)
	// A prior cancel request may have left the task paused. An explicit
	// cancellation must still be able to close it and preserve the evidence.
	_, err = store.db.ExecContext(ctx, `UPDATE runs SET cancel_requested_at=UTC_TIMESTAMP(6) WHERE tenant_id=? AND id=?`, p.Tenant, first.ID)
	check(t, err)
	canceled, err := store.Cancel(ctx, p, first.ID)
	check(t, err)
	if canceled.Status != "canceled" || canceled.EndedAt == nil || canceled.PausedAt != nil ||
		canceled.Tools[0].State != "unknown" || canceled.Tools[0].Result != paused.Tools[0].Result || canceled.Tools[1].State != "skipped" {
		t.Fatalf("cancel did not preserve the unknown tool and close the run: %+v", canceled)
	}
	duplicate, err := store.Cancel(ctx, p, first.ID)
	check(t, err)
	if duplicate.Version != canceled.Version {
		t.Fatal("cancel changed a run that was already closed")
	}
	history, _, err := store.History(ctx, p.Tenant, conversation.ID)
	check(t, err)
	if len(history) != 3 || history[1].ToolID != "unknown" || !strings.Contains(history[1].Text, "未确认") || history[2].ToolID != "next" {
		t.Fatalf("unexpected continuation history: %+v", history)
	}
	_, _ = claim(t, store, ctx, "unblocked", second)
}

func TestFeishuDurableInboxAndAtomicRunDelivery(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	incoming := application.Inbox{Tenant: p.Tenant, BindingID: "bot", MessageID: "one", ChatID: "thread", Sender: "alice", Kind: "text", Text: "original"}
	duplicate := incoming
	duplicate.Text = "changed"
	first, err := store.PutInbox(ctx, incoming)
	check(t, err)
	second, err := store.PutInbox(ctx, duplicate)
	check(t, err)
	if !first || second {
		t.Fatal("duplicate inbox accepted")
	}
	reopened, err := Open(ctx, os.Getenv("AGENT_MYSQL_TEST_DSN"))
	check(t, err)
	defer reopened.Close()
	pending, err := reopened.InboxPending(ctx, 20)
	check(t, err)
	if len(pending) != 1 || pending[0] != incoming {
		t.Fatalf("changed receipt %#v", pending)
	}
	conv, err := reopened.ChannelConversation(ctx, incoming, "agent", false)
	check(t, err)
	channel := domain.Principal{Tenant: p.Tenant, App: "feishu:bot", User: "alice"}
	run, err := reopened.Submit(ctx, channel, conv.ID, domain.Input{Text: "original"}, "message", "origin-1", &domain.Origin{BindingID: "bot", MessageID: "one", ChatID: "thread"})
	check(t, err)
	pending, err = reopened.InboxPending(ctx, 20)
	check(t, err)
	if len(pending) != 0 {
		t.Fatalf("run committed without closing its receipt: %#v", pending)
	}
	newMessage := incoming
	newMessage.MessageID = "new"
	newMessage.Text = "/new"
	_, err = store.PutInbox(ctx, newMessage)
	check(t, err)
	rotated, err := store.ChannelConversation(ctx, newMessage, "agent", true)
	check(t, err)
	replay, err := store.ChannelConversation(ctx, newMessage, "agent", true)
	check(t, err)
	if rotated.ID == conv.ID || replay.ID != rotated.ID {
		t.Fatalf("replayed /new rotated again: %s -> %s -> %s", conv.ID, rotated.ID, replay.ID)
	}
	check(t, store.CloseInbox(ctx, newMessage))
	lease, running := claim(t, store, ctx, "worker", run)
	if running.User != "alice" {
		t.Fatalf("lost input identity: %#v", running)
	}
	running.Status = "succeeded"
	running.Result = &domain.Message{ID: "feishu-answer", Role: "assistant", Text: "real answer"}
	_, err = store.Step(ctx, lease, running, []domain.Message{*running.Result}, nil, nil)
	check(t, err)
	deliveries, err := reopened.Deliveries(ctx, 20)
	check(t, err)
	found := false
	for _, delivery := range deliveries {
		if delivery.Tenant == p.Tenant && delivery.MessageID == incoming.MessageID && delivery.Text == "real answer" {
			found = true
			check(t, reopened.FinishDelivery(ctx, delivery.ID, "sent", ""))
		}
	}
	if !found {
		t.Fatalf("no reply to original message: %#v", deliveries)
	}
	deliveries, err = store.Deliveries(ctx, 20)
	check(t, err)
	for _, delivery := range deliveries {
		if delivery.Tenant == p.Tenant && delivery.Text == "real answer" {
			t.Fatal("sent reply reappeared")
		}
	}
}

func TestCancellationFencesLateAssistantResult(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conv := create(t, store, ctx, p, "cancel-race")
	run := submit(t, store, ctx, p, conv, "one", "start")
	lease, stale := claim(t, store, ctx, "worker", run)
	intent, err := store.Cancel(ctx, p, run.ID)
	check(t, err)
	if !intent.CancelRequested || intent.Status != "running" || intent.Version <= stale.Version {
		t.Fatalf("wrong running cancellation: %#v", intent)
	}
	answer := domain.Message{ID: "cancel-race-answer", Role: "assistant", Text: "late"}
	stale.Status, stale.Result = "succeeded", &answer
	_, err = store.Step(ctx, lease, stale, []domain.Message{answer}, nil, nil)
	expect(t, err, domain.ErrConflict)
	intent.Status, intent.Result = "succeeded", &answer
	final, err := store.Step(ctx, lease, intent, []domain.Message{answer}, nil, nil)
	check(t, err)
	if final.Status != "canceled" || final.Result != nil || final.EndedAt == nil {
		t.Fatalf("late answer won over stored cancellation: %#v", final)
	}
	history, _, err := store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if len(history) != 1 || history[0].Role != "user" {
		t.Fatalf("late assistant message entered committed history: %#v", history)
	}
	again, err := store.Cancel(ctx, p, run.ID)
	check(t, err)
	if again.Version != final.Version {
		t.Fatalf("repeated cancellation changed version %d to %d", final.Version, again.Version)
	}
}

func TestDeliveryMonitoringAndGuardedRetry(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	other := fixture(t, store, ctx)
	delivery := application.Delivery{ID: newID("delivery"), Tenant: p.Tenant, BindingID: "bot", MessageID: "one", Kind: "final", Text: "answer"}
	check(t, store.PutDelivery(ctx, delivery))
	check(t, store.FinishDelivery(ctx, delivery.ID, "failed", "request rejected"))
	saved, err := store.LookupDelivery(ctx, p.Tenant, delivery.ID)
	check(t, err)
	if saved.Attempts != 1 || saved.State != "failed" {
		t.Fatalf("lost failed delivery: %#v", saved)
	}
	_, err = store.LookupDelivery(ctx, other.Tenant, delivery.ID)
	expect(t, err, domain.ErrNotFound)
	err = store.RetryDelivery(ctx, other.Tenant, delivery.ID)
	expect(t, err, domain.ErrNotFound)
	check(t, store.RetryDelivery(ctx, p.Tenant, delivery.ID))
	err = store.RetryDelivery(ctx, p.Tenant, delivery.ID)
	expect(t, err, domain.ErrConflict)
	saved, err = store.LookupDelivery(ctx, p.Tenant, delivery.ID)
	check(t, err)
	if saved.Attempts != 1 || saved.State != "queued" {
		t.Fatalf("retry lost delivery evidence: %#v", saved)
	}
	check(t, store.FinishDelivery(ctx, delivery.ID, "unknown", "transport disconnected"))
	err = store.RetryDelivery(ctx, p.Tenant, delivery.ID)
	expect(t, err, domain.ErrConflict)
	listed, err := store.ListDeliveries(ctx, p.Tenant, 20)
	check(t, err)
	if len(listed) != 1 || listed[0].Attempts != 2 || listed[0].State != "unknown" {
		t.Fatalf("unexpected diagnostics: %#v", listed)
	}
}

func TestConcurrentConversationCreationUsesOriginalBinding(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	_, _, err := store.CreateConversation(ctx, p, "missing", "external", "idempotency-A")
	expect(t, err, domain.ErrNotFound)
	const requests = 12
	type result struct {
		conversation domain.Conversation
		created      bool
		err          error
	}
	replies := make(chan result, requests)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range requests {
		group.Go(func() {
			<-start
			c, created, err := store.CreateConversation(ctx, p, "agent", "external", "idempotency-"+string(rune('A'+i)))
			replies <- result{c, created, err}
		})
	}
	close(start)
	group.Wait()
	close(replies)
	id := ""
	creations := 0
	for reply := range replies {
		check(t, reply.err)
		if id == "" {
			id = reply.conversation.ID
		}
		if id != reply.conversation.ID {
			t.Fatalf("external key created more than one conversation")
		}
		if reply.created {
			creations++
		}
	}
	if creations != 1 {
		t.Fatalf("got %d conversation creations", creations)
	}
	_, _, err = store.CreateConversation(ctx, p, "different", "external", "different-agent")
	expect(t, err, domain.ErrConflict)
	conversations, err := store.ListConversations(ctx, p.Tenant, 100)
	check(t, err)
	if len(conversations) != 1 {
		t.Fatalf("unexpected conversations: %#v", conversations)
	}
}

func TestInterruptedDeliveryRemainsUnknownAfterReopen(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	receipt := application.Inbox{Tenant: p.Tenant, BindingID: "bot", MessageID: "thread-message", ChatID: "thread", Kind: "text", Payload: `{"app_id":"original"}`}
	_, err := store.PutInbox(ctx, receipt)
	check(t, err)
	delivery := application.Delivery{ID: newID("delivery"), Tenant: p.Tenant, BindingID: receipt.BindingID, MessageID: receipt.MessageID, Kind: "final", Text: "answer"}
	check(t, store.PutDelivery(ctx, delivery))
	attempt, err := store.BeginDelivery(ctx, delivery.ID)
	check(t, err)
	check(t, store.AuthorizeFinalReply(ctx, delivery.ID, attempt))
	if attempt != 1 {
		t.Fatalf("incorrect delivery attempt: %d", attempt)
	}
	_, err = store.BeginDelivery(ctx, delivery.ID)
	expect(t, err, domain.ErrConflict)
	reopened, err := Open(ctx, os.Getenv("AGENT_MYSQL_TEST_DSN"))
	check(t, err)
	defer reopened.Close()
	chat, payload, err := reopened.DeliverySource(ctx, p.Tenant, receipt.BindingID, receipt.MessageID)
	check(t, err)
	if chat != receipt.ChatID || payload != receipt.Payload {
		t.Fatalf("wrong reply source: %q %q", chat, payload)
	}
	_, err = store.db.ExecContext(ctx, "UPDATE deliveries SET next_attempt_at=UTC_TIMESTAMP(6) WHERE id=?", delivery.ID)
	check(t, err)
	pending, err := reopened.Deliveries(ctx, 50)
	check(t, err)
	for _, d := range pending {
		if d.ID == delivery.ID {
			t.Fatal("uncertain delivery was offered again")
		}
	}
	final, err := reopened.LookupDelivery(ctx, p.Tenant, delivery.ID)
	check(t, err)
	if final.State != "unknown" || final.Attempts != 1 {
		t.Fatalf("lost uncertain send attempt: %#v", final)
	}
	err = reopened.CompleteDelivery(ctx, delivery.ID, attempt, "sent", "late")
	expect(t, err, domain.ErrConflict)
	err = reopened.RetryDelivery(ctx, p.Tenant, delivery.ID)
	expect(t, err, domain.ErrConflict)
}

func TestRunDeadlineFixedOnFirstClaim(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	agent, err := store.GetResource(ctx, p.Tenant, "agent", "agent", 0)
	check(t, err)
	agent.Data = json.RawMessage(`{"policy":{"max_seconds":42}}`)
	agent, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	conv := create(t, store, ctx, p, "deadline")
	initial := submit(t, store, ctx, p, conv, "first", "deadline test")
	lease, run := claim(t, store, ctx, "worker", initial)
	if run.DeadlineAt == nil || run.StartedAt == nil || run.DeadlineAt.Sub(*run.StartedAt) != 42*time.Second {
		t.Fatalf("incorrect persisted execution deadline: %#v", run)
	}
	deadline := *run.DeadlineAt
	agent.Data = json.RawMessage(`{"policy":{"max_seconds":100}}`)
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	run.DeadlineAt = nil
	run, err = store.Step(ctx, lease, run, nil, nil, nil)
	check(t, err)
	if run.DeadlineAt == nil || !run.DeadlineAt.Equal(deadline) {
		t.Fatalf("runtime step changed original deadline: %#v", run)
	}
	_, err = store.db.ExecContext(ctx, "UPDATE conversations SET lease_expires_at=UTC_TIMESTAMP(6) WHERE tenant_id=? AND id=?", p.Tenant, conv.ID)
	check(t, err)
	_, run = claim(t, store, ctx, "worker", initial)
	if run.DeadlineAt == nil || !run.DeadlineAt.Equal(deadline) {
		t.Fatalf("takeover used new policy for original deadline: %#v", run)
	}
}

func TestHistoricalZeroMessageCursorRemainsEmpty(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conversation := create(t, store, ctx, p, "zero-snapshot")
	if conversation.MessageSeq != 0 {
		t.Fatalf("new conversation has message sequence %d", conversation.MessageSeq)
	}
	queued := submit(t, store, ctx, p, conversation, "message", "arrived after snapshot")
	claim(t, store, ctx, "worker", queued)

	messages, err := store.Messages(ctx, p, conversation.ID, conversation.MessageSeq, 20)
	check(t, err)
	if len(messages) != 0 {
		t.Fatalf("zero message boundary included later messages: %#v", messages)
	}
	messages, err = store.Messages(ctx, p, conversation.ID, -1, 20)
	check(t, err)
	if len(messages) != 1 || messages[0].Text != "arrived after snapshot" {
		t.Fatalf("latest page did not include committed message: %#v", messages)
	}
}

func TestConfigurationChangePreventsStaleToolPermit(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	conversation := create(t, store, ctx, p, "stale-tool-permit")
	queued := submit(t, store, ctx, p, conversation, "message", "tool request")
	lease, running := claim(t, store, ctx, "worker", queued)
	call := domain.ToolCall{ID: "tool-1", Name: "check", State: "pending"}
	running.Tools = []domain.ToolCall{call}
	running, err := store.Step(ctx, lease, running, []domain.Message{{Role: "assistant", Tools: []domain.ToolCall{call}}}, nil, nil)
	check(t, err)

	before, err := store.ConfigurationVersion(ctx)
	check(t, err)
	agent, err := store.GetResource(ctx, p.Tenant, "agent", "agent", 0)
	check(t, err)
	agent.Data = json.RawMessage(`{"prompt":"changed"}`)
	_, err = store.PutResource(ctx, agent, agent.Version-1)
	expect(t, err, domain.ErrConflict)
	afterConflict, err := store.ConfigurationVersion(ctx)
	check(t, err)
	if afterConflict != before {
		t.Fatalf("failed resource mutation advanced configuration from %d to %d", before, afterConflict)
	}
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)

	next := running
	call.State = "executing"
	next.Tools = []domain.ToolCall{call}
	event := domain.Event{Type: "tool.status_changed", Data: map[string]string{"call_id": call.ID, "status": call.State}}
	_, err = store.GrantTool(ctx, lease, next, event, before)
	expect(t, err, domain.ErrConfigurationChanged)

	saved, err := store.GetRun(ctx, p, running.ID)
	check(t, err)
	if saved.Version != running.Version || saved.Tools[0].State != "pending" {
		t.Fatalf("stale permission left a saved authorization: %#v", saved)
	}
	advanced, err := store.ConfigurationVersion(ctx)
	check(t, err)
	if advanced != before+1 {
		t.Fatalf("successful revision should advance configuration once, got %d to %d", before, advanced)
	}
	granted, err := store.GrantTool(ctx, lease, next, event, advanced)
	check(t, err)
	if granted.Tools[0].State != "executing" || granted.Version != running.Version+1 {
		t.Fatalf("revalidated grant failed to advance the tool: %#v", granted)
	}
	events, err := store.Events(ctx, p, conversation.ID, 0, 20)
	check(t, err)
	grants := 0
	for _, event := range events {
		if event.Type == "tool.status_changed" {
			grants++
		}
	}
	if grants != 1 {
		t.Fatalf("expected exactly one committed tool grant event, got %d", grants)
	}
}

func TestInboxBackoffPreservesChatOrderWithoutStarvingOtherChats(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	head := application.Inbox{Tenant: p.Tenant, BindingID: "bot", ChatID: "chat-a", MessageID: "first", Kind: "text", Text: "first"}
	following := head
	following.MessageID, following.Text = "second", "second"
	other := head
	other.ChatID, other.MessageID = "chat-b", "other"
	for _, receipt := range []application.Inbox{head, following, other} {
		_, err := store.PutInbox(ctx, receipt)
		check(t, err)
	}
	pending, err := store.InboxPending(ctx, 1)
	check(t, err)
	if len(pending) != 1 || pending[0] != head {
		t.Fatalf("incorrect first receipt: %#v", pending)
	}
	check(t, store.RetryInbox(ctx, head, "transient internal error"))
	pending, err = store.InboxPending(ctx, 10)
	check(t, err)
	if len(pending) != 1 || pending[0] != other {
		t.Fatalf("delayed chat blocked another chat or let its own tail overtake: %#v", pending)
	}
	check(t, store.CloseInbox(ctx, other))
	for range 4 {
		_, err := store.db.ExecContext(ctx, "UPDATE inbox SET next_attempt_at=UTC_TIMESTAMP(6) WHERE tenant_id=? AND binding_id=? AND message_id=?", p.Tenant, head.BindingID, head.MessageID)
		check(t, err)
		check(t, store.RetryInbox(ctx, head, "terminal internal error"))
	}
	pending, err = store.InboxPending(ctx, 10)
	check(t, err)
	if len(pending) != 1 || pending[0] != following {
		t.Fatalf("exhausted receipt did not unblock next message: %#v", pending)
	}
	var attempts int
	var detail string
	var failed bool
	err = store.db.QueryRowContext(ctx, "SELECT attempts,last_error,failed_at IS NOT NULL FROM inbox WHERE tenant_id=? AND message_id=?",
		p.Tenant, head.MessageID).Scan(&attempts, &detail, &failed)
	check(t, err)
	if attempts != 5 || !failed || detail != "terminal internal error" {
		t.Fatalf("failed inbox receipt lost retry evidence: %d, %t, %q", attempts, failed, detail)
	}
	replies, err := store.ListDeliveries(ctx, p.Tenant, 10)
	check(t, err)
	if len(replies) != 1 || replies[0].MessageID != head.MessageID || replies[0].Text != "暂时无法处理该消息。" {
		t.Fatalf("terminal delivery incorrect: %#v", replies)
	}
	check(t, store.RejectInbox(ctx, following, "不支持此消息。"))
	check(t, store.RejectInbox(ctx, following, "重复失败。"))
	replies, err = store.ListDeliveries(ctx, p.Tenant, 10)
	check(t, err)
	if len(replies) != 2 || replies[0].MessageID != following.MessageID || replies[0].Text != "不支持此消息。" {
		t.Fatalf("permanent rejection failed to queue original reply: %#v", replies)
	}
}
