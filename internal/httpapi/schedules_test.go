package httpapi_test

import (
	"bytes"
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/scheduler"
	"io"
	"net/http"
	"testing"
)

func TestScheduleHTTPManualCASAndBackgroundExecution(t *testing.T) {
	f := controlFixture(t)
	res, b := f.request(t, "POST", "/admin/v1/tenants/a/schedules", "admin-key", "create", `{"id":"daily","trigger":{"type":"interval","interval_seconds":60},"binding_id":"binding","input_template":{"content":[{"type":"text","text":"scheduled"}]}}`)
	expect(t, res, b, 201)
	schedule := decode[core.Schedule](t, b)
	if !schedule.Enabled || schedule.Timezone != "Asia/Shanghai" {
		t.Fatal(schedule)
	}
	res, b = f.request(t, "GET", "/admin/v1/tenants/b/schedules/daily", "admin-key", "", nil)
	expect(t, res, b, 404)
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/schedules", "narrow", "", nil)
	expect(t, res, b, 403)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/schedules/daily/triggers", "admin-key", "trigger", `{}`)
	expect(t, res, b, 202)
	run := decode[core.Run](t, b)
	if done := f.adminTerminal(t, run.ID); done.Status != "succeeded" || done.Trigger != "manual" {
		t.Fatal(done)
	}
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/schedules/daily/triggers", "admin-key", "trigger", `{}`)
	expect(t, res, b, 202)
	if decode[core.Run](t, b).ID != run.ID {
		t.Fatal("manual replay created Run")
	}
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/schedules/daily", "admin-key", "", nil)
	expect(t, res, b, 200)
	after := decode[core.Schedule](t, b)
	if !after.NextRunAt.Equal(schedule.NextRunAt) {
		t.Fatal("manual changed next point")
	}
	tag := res.Header.Get("ETag")
	patch := func(key, match, text string) (*http.Response, []byte) {
		req, _ := http.NewRequest("PATCH", f.url+"/admin/v1/tenants/a/schedules/daily", bytes.NewBufferString(text))
		req.Header.Set("Authorization", "Bearer admin-key")
		req.Header.Set("Content-Type", "application/merge-patch+json")
		req.Header.Set("Idempotency-Key", key)
		if match != "" {
			req.Header.Set("If-Match", match)
		}
		res, e := f.client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, b
	}
	res, b = patch("disable", "", `{"enabled":false}`)
	expect(t, res, b, 428)
	res, b = patch("disable", tag, `{"enabled":false}`)
	expect(t, res, b, 200)
	res, b = patch("disable", tag, `{"enabled":false}`)
	expect(t, res, b, 200)
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/schedules/daily/triggers", "admin-key", "disabled-trigger", `{}`)
	expect(t, res, b, 409)
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/schedules/daily/firings", "admin-key", "", nil)
	expect(t, res, b, 200)
	history := decode[core.Page[core.ScheduleFiring]](t, b)
	if len(history.Items) != 1 || history.Items[0].ScheduledFor != nil {
		t.Fatal(history)
	}
	res, b = f.request(t, "POST", "/admin/v1/tenants/a/schedules", "admin-key", "timer", `{"id":"timer","trigger":{"type":"interval","interval_seconds":1},"binding_id":"binding","input_template":{"content":[{"type":"text","text":"scheduled"}]}}`)
	expect(t, res, b, 201)
	timer := decode[core.Schedule](t, b)
	worker := scheduler.New(f.store, func(_ context.Context, s core.Schedule) (core.AgentConfig, error) {
		return f.cfg.Resolve(s.TenantID, s.BindingID, s.AgentID)
	}, scheduler.Options{Wake: f.runtime.Wake})
	fired, e := worker.Once(t.Context(), timer.NextRunAt)
	if e != nil || fired == nil || fired.Status != "submitted" {
		t.Fatal(fired, e)
	}
	if done := f.adminTerminal(t, fired.RunID); done.Status != "succeeded" || done.Trigger != "scheduled" {
		t.Fatal(done)
	}
	res, b = f.request(t, "GET", "/admin/v1/tenants/a/schedules/timer", "admin-key", "", nil)
	expect(t, res, b, 200)
	deleteTag := res.Header.Get("ETag")
	for i := 0; i < 2; i++ {
		request, _ := http.NewRequest("DELETE", f.url+"/admin/v1/tenants/a/schedules/timer", nil)
		request.Header.Set("Authorization", "Bearer admin-key")
		request.Header.Set("Idempotency-Key", "delete-timer")
		request.Header.Set("If-Match", deleteTag)
		response, e := f.client.Do(request)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := io.ReadAll(response.Body)
		response.Body.Close()
		expect(t, response, raw, 204)
	}

}
