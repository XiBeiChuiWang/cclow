package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/scheduler"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"strconv"
	"strings"
	"time"
)

func (a *api) registerSchedules(h *server.Hertz) {
	h.POST("/v1/schedules", a.wrap(a.createSchedule))
	h.GET("/v1/schedules", a.wrap(a.listSchedules))
	h.GET("/v1/schedules/:schedule_id", a.wrap(a.getSchedule))
	h.PATCH("/v1/schedules/:schedule_id", a.wrap(a.updateSchedule))
	h.DELETE("/v1/schedules/:schedule_id", a.wrap(a.updateSchedule))
	h.POST("/v1/schedules/:schedule_id/triggers", a.wrap(a.triggerSchedule))
	h.GET("/v1/schedules/:schedule_id/firings", a.wrap(a.scheduleFirings))
}
func (a *api) scheduleConfig(ctx context.Context, v core.Schedule) (core.AgentConfig, error) {
	return a.cfg.Resolve(v.TenantID, v.BindingID, v.AgentID)
}
func (a *api) normalizeSchedule(p core.Principal, d core.ScheduleDefinition) (core.ScheduleDefinition, core.AgentConfig, error) {
	cfg, e := a.cfg.Resolve(p.TenantID, d.BindingID, d.AgentID)
	if e != nil {
		return d, cfg, e
	}
	if !p.Allows(cfg.AgentID, cfg.BindingID) {
		return d, cfg, core.NotFound()
	}
	d.AgentID = cfg.AgentID
	d, e = scheduler.Normalize(d, time.Now().UTC(), 1)
	return d, cfg, e
}
func (a *api) createSchedule(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var d core.ScheduleDefinition
	if e = body(c, &d); e != nil {
		return e
	}
	var raw map[string]json.RawMessage
	json.Unmarshal(c.Request.Body(), &raw)
	if _, ok := raw["enabled"]; !ok {
		d.Enabled = true
	}
	if d.ID == "" {
		d.ID = "schedule_" + hash([]byte(p.TenantID + ":" + p.SubjectID + ":" + key))[:24]
	}
	if !config.ValidID(d.ID) {
		return core.Invalid("INVALID_ID", "schedule ID is invalid")
	}
	d, cfg, e := a.normalizeSchedule(p, d)
	if e != nil {
		return e
	}
	result, replayed, e := a.control.Store.CreateSchedule(ctx, p, d, key, cfg, tenantFileAccess(c, p), time.Now().UTC())
	if e != nil {
		return e
	}
	replay(c, replayed)
	c.Response.Header.Set("ETag", result.ETag())
	c.Response.Header.Set("Location", "/v1/schedules/"+result.ID)
	writeJSON(c, 201, result)
	return nil
}
func (a *api) getSchedule(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	v, e := a.control.Store.GetSchedule(ctx, p, c.Param("schedule_id"))
	if e != nil {
		return e
	}
	c.Response.Header.Set("ETag", v.ETag())
	if string(c.Request.Header.Peek("If-None-Match")) == v.ETag() {
		c.SetStatusCode(304)
		return nil
	}
	writeJSON(c, 200, v)
	return nil
}
func (a *api) listSchedules(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	var enabled *bool
	if value := c.Query("enabled"); value != "" {
		b, e := strconv.ParseBool(value)
		if e != nil {
			return core.Invalid("INVALID_ENABLED", "enabled must be true or false")
		}
		enabled = &b
		o.Status = value
	}
	page, e := a.control.Store.ListSchedules(ctx, p, o, enabled)
	if e == nil {
		writeJSON(c, 200, page)
	}
	return e
}
func (a *api) updateSchedule(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	expected := string(c.Request.Header.Peek("If-Match"))
	if expected == "" {
		return core.Precondition(true)
	}
	old, e := a.control.Store.GetScheduleForMutation(ctx, p, c.Param("schedule_id"))
	if e != nil {
		return e
	}
	retired := string(c.Method()) == "DELETE"
	d := old.ScheduleDefinition
	var cfg core.AgentConfig
	if !retired {
		if !strings.HasPrefix(string(c.Request.Header.ContentType()), "application/merge-patch+json") {
			return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "application/merge-patch+json required", HTTPStatus: 415}
		}
		raw, e := mergePatch(jsonDataHTTP(d), c.Request.Body())
		if e != nil {
			return e
		}
		if e = control.Decode(raw, &d); e != nil {
			return e
		}
		if d.ID != old.ID {
			return core.Invalid("IMMUTABLE_ID", "schedule ID cannot change")
		}
		d, cfg, e = a.normalizeSchedule(p, d)
		if e != nil {
			return e
		}
	}
	requestHash := sha256.Sum256(append([]byte(string(c.Method())+"\x00"+expected+"\x00"), c.Request.Body()...))
	result, replayed, e := a.control.Store.UpdateSchedule(ctx, p, old.ID, expected, key, d, cfg, tenantFileAccess(c, p), retired, time.Now().UTC(), requestHash[:])
	if e != nil {
		return e
	}
	replay(c, replayed)
	c.Response.Header.Set("ETag", result.ETag())
	if retired {
		c.SetStatusCode(204)
	} else {
		writeJSON(c, 200, result)
	}
	return nil
}
func jsonDataHTTP(v any) []byte { b, _ := json.Marshal(v); return b }
func (a *api) triggerSchedule(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in struct{}
	if e = body(c, &in); e != nil {
		return e
	}
	run, replayed, e := a.control.Store.TriggerSchedule(ctx, p, c.Param("schedule_id"), key, time.Now().UTC(), a.scheduleConfig)
	if e != nil {
		return e
	}
	replay(c, replayed)
	a.runtime.Wake()
	c.Response.Header.Set("Location", "/v1/runs/"+run.ID)
	writeJSON(c, 202, run)
	return nil
}
func (a *api) scheduleFirings(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	page, e := a.control.Store.ListScheduleFirings(ctx, p, c.Param("schedule_id"), o)
	if e == nil {
		writeJSON(c, 200, page)
	}
	return e
}
