package mysql_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/scheduler"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func scheduleDefinition() core.ScheduleDefinition {
	return core.ScheduleDefinition{ID: "daily", Name: "Daily", Trigger: core.ScheduleTrigger{Type: "interval", IntervalSeconds: 10}, BindingID: "binding", AgentID: "agent", Enabled: true, InputTemplate: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "scheduled input"}}}}
}
func scheduleResolver(_ context.Context, v core.Schedule) (core.AgentConfig, error) {
	return cfg(v.TenantID), nil
}
func TestScheduleFiringAtomicAcrossWorkersAndReopen(t *testing.T) {
	s, dsn := setup(t)
	at := time.Now().UTC().Truncate(time.Second)
	def, _ := scheduler.Normalize(scheduleDefinition(), at, 1)
	schedule, _, e := s.CreateSchedule(ctx, principal("a"), def, "create", cfg("a"), false, at)
	if e != nil {
		t.Fatal(e)
	}
	due := schedule.NextRunAt
	var wg sync.WaitGroup
	results := make(chan *core.ScheduleFiring, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Go(func() { f, e := s.FireDueSchedule(ctx, due, scheduleResolver); results <- f; errs <- e })
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	fired := 0
	var firing *core.ScheduleFiring
	for f := range results {
		if f != nil {
			fired++
			firing = f
		}
	}
	if fired != 1 || firing.Status != "submitted" || firing.RunID == "" {
		t.Fatal(fired, firing)
	}
	reopened, e := storemysql.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	saved, e := reopened.GetSchedule(ctx, principal("a"), schedule.ID)
	if e != nil || !saved.NextRunAt.After(due) {
		t.Fatal(saved, e)
	}
	page, e := reopened.ListScheduleFirings(ctx, principal("a"), schedule.ID, core.ListOptions{})
	if e != nil || len(page.Items) != 1 {
		t.Fatal(page, e)
	}
	runs, e := reopened.ListRuns(ctx, "a", core.ListOptions{})
	if e != nil || len(runs.Items) != 1 || runs.Items[0].Trigger != "scheduled" {
		t.Fatal(runs, e)
	}
	raw, _ := json.Marshal(runs.Items[0])
	var projection struct {
		Metadata map[string]json.RawMessage `json:"metadata"`
	}
	json.Unmarshal(raw, &projection)
	if string(projection.Metadata["schedule_id"]) != `"daily"` {
		t.Fatal("Run input metadata was dropped", string(raw))
	}

	overlap, e := reopened.FireDueSchedule(ctx, saved.NextRunAt, scheduleResolver)
	if e != nil || overlap == nil || overlap.Status != "skipped" || overlap.Reason != "overlap" {
		t.Fatal(overlap, e)
	}
}
func TestScheduleManualIdempotencyAndMisfires(t *testing.T) {
	s, _ := setup(t)
	at := time.Now().UTC().Truncate(time.Second)
	def, _ := scheduler.Normalize(scheduleDefinition(), at, 1)
	schedule, _, e := s.CreateSchedule(ctx, principal("a"), def, "create", cfg("a"), false, at)
	if e != nil {
		t.Fatal(e)
	}
	run, dup, e := s.TriggerSchedule(ctx, principal("a"), schedule.ID, "manual", at, scheduleResolver)
	if e != nil || dup {
		t.Fatal(run, e)
	}
	again, dup, e := s.TriggerSchedule(ctx, principal("a"), schedule.ID, "manual", at, scheduleResolver)
	if e != nil || !dup || again.ID != run.ID {
		t.Fatal(again, e)
	}
	saved, _ := s.GetSchedule(ctx, principal("a"), schedule.ID)
	if !saved.NextRunAt.Equal(schedule.NextRunAt) {
		t.Fatal("manual consumed regular occurrence")
	}
	if _, _, e = s.TriggerSchedule(ctx, principal("a"), schedule.ID, "overlap", at, scheduleResolver); core.AsError(e).Code != "SCHEDULE_OVERLAP" {
		t.Fatal(e)
	}
	if _, _, e = s.RequestCancel(ctx, core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "admin"}, run.ID, "cancel"); e != nil {
		t.Fatal(e)
	}
	firing, e := s.FireDueSchedule(ctx, schedule.NextRunAt.Add(time.Hour), scheduleResolver)
	if e != nil || firing == nil || firing.Status != "submitted" || !firing.Misfire {
		t.Fatal(firing, e)
	}
	saved, _ = s.GetSchedule(ctx, principal("a"), schedule.ID)
	if !saved.NextRunAt.After(schedule.NextRunAt.Add(time.Hour)) {
		t.Fatal("unbounded catch-up", saved)
	}
	def.ID = "skip"
	def.MisfirePolicy = "skip"
	other, _, e := s.CreateSchedule(ctx, principal("a"), def, "skip-create", cfg("a"), false, at)
	if e != nil {
		t.Fatal(e)
	}
	skipped, e := s.FireDueSchedule(ctx, other.NextRunAt.Add(time.Hour), scheduleResolver)
	if e != nil || skipped == nil || skipped.Status != "skipped" || skipped.Reason != "misfire" {
		t.Fatal(skipped, e)
	}
}

func TestScheduleCannotRegisterRetiredConfigurationTarget(t *testing.T) {
	s, _ := setup(t)
	_, _, e := s.MutateResource(ctx, principal("a"), core.ResourceMutation{Kind: "channel-bindings", ID: "binding", Body: []byte(`{"id":"binding","agent_id":"agent","kind":"api"}`), Retired: true, Key: "retire"})
	if e != nil {
		t.Fatal(e)
	}
	def := scheduleDefinition()
	if _, _, e = s.CreateSchedule(ctx, principal("a"), def, "schedule", cfg("a"), false, time.Now()); core.AsError(e).HTTPStatus != 404 {
		t.Fatal("stale snapshot registered retired target", e)
	}
}

func TestScheduleFiringRollbackKeepsOccurrenceAndQueueAtomic(t *testing.T) {
	s, dsn := setup(t)
	at := time.Now().UTC().Truncate(time.Second)
	def := scheduleDefinition()
	v, _, e := s.CreateSchedule(ctx, principal("a"), def, "create", cfg("a"), false, at)
	if e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("CREATE TRIGGER fail_schedule_firing BEFORE INSERT ON schedule_firings FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='injected transaction failure'"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.FireDueSchedule(ctx, v.NextRunAt, scheduleResolver); e == nil {
		t.Fatal("injected firing storage failure acknowledged")
	}
	runs, e := s.ListRuns(ctx, "a", core.ListOptions{})
	if e != nil || len(runs.Items) != 0 {
		t.Fatal("orphan scheduled Run committed", runs, e)
	}
	saved, e := s.GetSchedule(ctx, principal("a"), v.ID)
	if e != nil || !saved.NextRunAt.Equal(v.NextRunAt) {
		t.Fatal("failed transaction consumed occurrence", saved, e)
	}
	if _, e = db.Exec("DROP TRIGGER fail_schedule_firing"); e != nil {
		t.Fatal(e)
	}
	if f, e := s.FireDueSchedule(ctx, v.NextRunAt, scheduleResolver); e != nil || f == nil || f.Status != "submitted" {
		t.Fatal(f, e)
	}
}
func TestScheduledRunReusesFinalDeliveryOutbox(t *testing.T) {
	s, _ := setup(t)
	at := time.Now().UTC().Truncate(time.Second)
	def := scheduleDefinition()
	v, _, e := s.CreateSchedule(ctx, principal("a"), def, "create", deliveryConfig(), false, at)
	if e != nil {
		t.Fatal(e)
	}
	f, e := s.FireDueSchedule(ctx, v.NextRunAt, func(context.Context, core.Schedule) (core.AgentConfig, error) { return deliveryConfig(), nil })
	if e != nil || f == nil {
		t.Fatal(f, e)
	}
	claim, e := s.Claim(ctx, "worker", time.Second)
	if e != nil || claim == nil {
		t.Fatal(claim, e)
	}
	s.Admit(ctx, claim.Lease)
	attempt, e := s.StartAttempt(ctx, claim.Lease, core.ModelRequest{})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CommitResponse(ctx, claim.Lease, attempt, core.ModelResponse{Text: "scheduled answer", FinishReason: "stop"}); e != nil {
		t.Fatal(e)
	}
	deliveries, e := s.ListDeliveries(ctx, "a", core.ListOptions{RunID: f.RunID})
	if e != nil || len(deliveries.Items) != 1 || deliveries.Items[0].EventType != "run.completed" {
		t.Fatal(deliveries, e)
	}
}

func TestTwoPersistentSchedulerWorkersWakeOneRun(t *testing.T) {
	s, _ := setup(t)
	def := scheduleDefinition()
	def.Trigger.IntervalSeconds = 1
	at := time.Now().UTC().Add(-time.Second)
	v, _, e := s.CreateSchedule(ctx, principal("a"), def, "create", cfg("a"), false, at)
	if e != nil {
		t.Fatal(e)
	}
	var wakes atomic.Int32
	workers := []*scheduler.Worker{scheduler.New(s, scheduleResolver, scheduler.Options{PollInterval: 10 * time.Millisecond, Wake: func() { wakes.Add(1) }}), scheduler.New(s, scheduleResolver, scheduler.Options{PollInterval: 10 * time.Millisecond, Wake: func() { wakes.Add(1) }})}
	for _, w := range workers {
		w.Start(ctx)
	}
	defer func() {
		for _, w := range workers {
			closeCtx, cancel := context.WithTimeout(ctx, time.Second)
			w.Close(closeCtx)
			cancel()
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		firings, e := s.ListScheduleFirings(ctx, principal("a"), v.ID, core.ListOptions{})
		if e != nil {
			t.Fatal(e)
		}
		if len(firings.Items) > 0 && wakes.Load() > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background timer did not fire")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if wakes.Load() != 1 {
		t.Fatal("duplicate background wake", wakes.Load())
	}
	runs, e := s.ListRuns(ctx, "a", core.ListOptions{})
	if e != nil || len(runs.Items) != 1 {
		t.Fatal(runs, e)
	}
}
