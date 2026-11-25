package scheduler_test

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/scheduler"
	"testing"
	"time"
)

func TestFiveFieldCronTimezoneDSTAndInterval(t *testing.T) {
	after := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	spec := core.ScheduleDefinition{Trigger: core.ScheduleTrigger{Type: "cron", Expression: "0 9 * * *"}, Timezone: "Asia/Shanghai", BindingID: "binding", AgentID: "agent", InputTemplate: core.Input{Content: []core.ContentBlock{{Type: "text", Text: "daily"}}}, Enabled: true}
	normalized, e := scheduler.Normalize(spec, after, 1)
	if e != nil {
		t.Fatal(e)
	}
	next, e := scheduler.Next(normalized, after)
	if e != nil || !next.Equal(after.Add(time.Hour)) {
		t.Fatal(next, e)
	}
	for _, expression := range []string{"0 0 9 * * *", "@every 1m", "0 0 31 2 *", "TZ=UTC 0 9 * * *"} {
		bad := spec
		bad.Trigger.Expression = expression
		if _, e = scheduler.Normalize(bad, after, 1); e == nil {
			t.Fatal("invalid cron accepted", expression)
		}
	}
	spring := spec
	spring.Timezone = "America/New_York"
	spring.Trigger.Expression = "30 2 * * *"
	start := time.Date(2027, 3, 14, 5, 0, 0, 0, time.UTC)
	next, e = scheduler.Next(spring, start)
	if e != nil || next.In(mustLocation(t, "America/New_York")).Day() != 15 {
		t.Fatal("nonexistent DST time was scheduled", next, e)
	}
	interval := spec
	interval.Trigger = core.ScheduleTrigger{Type: "interval", IntervalSeconds: 5}
	next, e = scheduler.Next(interval, after)
	if e != nil || !next.Equal(after.Add(5*time.Second)) {
		t.Fatal(next, e)
	}
	if _, e = scheduler.Normalize(interval, after, 6); e == nil {
		t.Fatal("platform minimum interval ignored")
	}
}
func mustLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	l, e := time.LoadLocation(name)
	if e != nil {
		t.Fatal(e)
	}
	return l
}
