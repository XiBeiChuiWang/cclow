// Package scheduler computes calendar points; MySQL remains the scheduling authority.
package scheduler

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/robfig/cron/v3"
	"strings"
	"time"
	_ "time/tzdata"
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

func Normalize(s core.ScheduleDefinition, at time.Time, minInterval int64) (core.ScheduleDefinition, error) {
	if s.Timezone == "" {
		s.Timezone = "Asia/Shanghai"
	}
	if _, e := time.LoadLocation(s.Timezone); e != nil || s.Timezone == "Local" {
		return s, core.Invalid("INVALID_TIMEZONE", "IANA timezone is required")
	}
	if s.ConversationPolicy.Type == "" {
		s.ConversationPolicy.Type = "independent"
	}
	if s.ConversationPolicy.Type != "independent" && s.ConversationPolicy.Type != "existing" || s.ConversationPolicy.Type == "existing" && s.ConversationPolicy.ConversationID == "" || s.ConversationPolicy.Type == "independent" && s.ConversationPolicy.ConversationID != "" {
		return s, core.Invalid("INVALID_CONVERSATION_POLICY", "independent or a fixed existing conversation is required")
	}
	if s.MisfirePolicy == "" {
		s.MisfirePolicy = "coalesce"
	}
	if s.OverlapPolicy == "" {
		s.OverlapPolicy = "skip"
	}
	if s.MisfirePolicy != "coalesce" && s.MisfirePolicy != "skip" || s.OverlapPolicy != "skip" {
		return s, core.Invalid("INVALID_SCHEDULE_POLICY", "supported misfire policies are coalesce/skip, overlap policy is skip")
	}
	if len(s.Name) > 256 || s.BindingID == "" || len(s.Metadata) > 128 {
		return s, core.Invalid("INVALID_SCHEDULE", "invalid schedule target or metadata")
	}
	raw, _ := json.Marshal(s.Metadata)
	if len(raw) > 16<<10 {
		return s, core.Invalid("METADATA_TOO_LARGE", "schedule metadata exceeds 16 KiB")
	}
	if e := s.InputTemplate.Validate(); e != nil {
		return s, e
	}
	switch s.Trigger.Type {
	case "cron":
		if s.Trigger.IntervalSeconds != 0 || len(strings.Fields(s.Trigger.Expression)) != 5 || strings.ContainsAny(s.Trigger.Expression, "=?#@") {
			return s, core.Invalid("INVALID_CRON", "standard five-field cron is required")
		}
	case "interval":
		if s.Trigger.Expression != "" || s.Trigger.IntervalSeconds < max(minInterval, 1) || s.Trigger.IntervalSeconds > 31536000 {
			return s, core.Invalid("INVALID_INTERVAL", "interval must fit platform limits and at most one year")
		}
	default:
		return s, core.Invalid("INVALID_TRIGGER", "cron or interval trigger is required")
	}
	if _, e := Next(s, at); e != nil {
		return s, e
	}
	return s, nil
}
func Next(s core.ScheduleDefinition, after time.Time) (time.Time, error) {
	after = after.UTC().Truncate(time.Microsecond)
	if s.Trigger.Type == "interval" {
		return after.UTC().Add(time.Duration(s.Trigger.IntervalSeconds) * time.Second), nil
	}
	rule, e := parser.Parse("CRON_TZ=" + s.Timezone + " " + s.Trigger.Expression)
	if e != nil {
		return time.Time{}, core.Invalid("INVALID_CRON", "invalid five-field cron expression")
	}
	next := rule.Next(after)
	if next.IsZero() {
		return next, core.Invalid("INVALID_CRON", "cron has no occurrence within five years")
	}
	return next.UTC(), nil
}

// Advance coalesces missed points without iterating over a downtime backlog.
func Advance(s core.ScheduleDefinition, scheduled, at time.Time) (time.Time, bool, error) {
	next, e := Next(s, scheduled)
	if e != nil {
		return next, false, e
	}
	if next.After(at) {
		return next, false, nil
	}
	if s.Trigger.Type == "interval" {
		duration := time.Duration(s.Trigger.IntervalSeconds) * time.Second
		steps := at.Sub(scheduled)/duration + 1
		return scheduled.Add(steps * duration), true, nil
	}
	future, e := Next(s, at)
	return future, true, e
}
