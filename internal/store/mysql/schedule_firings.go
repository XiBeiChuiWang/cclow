package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/scheduler"
	"time"
)

func scheduleOverlap(ctx context.Context, tx *sql.Tx, v core.Schedule) (bool, error) {
	var active int
	e := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM schedule_firings f JOIN runs r ON r.tenant_id=f.tenant_id AND r.id=f.run_id WHERE f.tenant_id=? AND f.schedule_id=? AND r.status NOT IN ('succeeded','failed','canceled')", v.TenantID, v.ID).Scan(&active)
	return active > 0, e
}
func (s *Store) enqueueSchedule(ctx context.Context, tx *sql.Tx, v core.Schedule, firing core.ScheduleFiring, cfg core.AgentConfig) (core.Run, error) {
	p := v.Principal()
	conversation := v.ConversationPolicy.ConversationID
	if v.ConversationPolicy.Type == "independent" {
		c, _, e := s.createConversationInTx(ctx, tx, p, core.CreateConversation{BindingID: v.BindingID, AgentID: v.AgentID, Title: v.Name, Metadata: map[string]json.RawMessage{"schedule_id": jsonData(v.ID)}}, "schedule-conversation:"+firing.ID)
		if e != nil {
			return core.Run{}, e
		}
		conversation = c.ID
	}
	source := "schedule:" + v.ID + ":" + firing.ID
	if firing.ScheduledFor != nil {
		source = "schedule:" + v.ID + ":" + firing.ScheduledFor.UTC().Format(time.RFC3339Nano)
	}
	if v.ConversationPolicy.Type == "existing" {
		target, e := readScheduleConversation(ctx, tx, v.TenantID, conversation)
		if e != nil {
			return core.Run{}, e
		}
		if target.BindingID != v.BindingID || target.AgentID != v.AgentID || target.Purpose == "debug" {
			return core.Run{}, core.NotFound()
		}
		p.Access = core.ConversationAccess(target)
	}
	metadata := map[string]json.RawMessage{}
	for k, value := range v.Metadata {
		metadata[k] = value
	}
	metadata["schedule_id"] = jsonData(v.ID)
	metadata["firing_id"] = jsonData(firing.ID)
	if firing.ScheduledFor != nil {
		metadata["scheduled_for"] = jsonData(firing.ScheduledFor)
	}
	run, _, e := s.submitRunInTx(ctx, tx, p, conversation, core.CreateRun{SourceRequestID: source, Input: v.InputTemplate, Metadata: metadata, DeliveryEndpointID: v.DeliveryEndpointID, TriggerType: firing.TriggerType, AllowTenantFiles: v.AllowTenantFiles}, "schedule-run:"+firing.ID, cfg)
	return run, e
}
func insertFiring(ctx context.Context, tx *sql.Tx, f core.ScheduleFiring) error {
	var runID any
	if f.RunID != "" {
		runID = f.RunID
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO schedule_firings(tenant_id,id,schedule_id,scheduled_for,run_id,data) VALUES(?,?,?,?,?,?)", f.TenantID, f.ID, f.ScheduleID, f.ScheduledFor, runID, jsonData(f))
	return retryConcurrentInsert(e)
}
func (s *Store) FireDueSchedule(ctx context.Context, at time.Time, resolve core.ScheduleConfigResolver) (*core.ScheduleFiring, error) {
	var result *core.ScheduleFiring
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		result = nil
		var raw []byte
		e := tx.QueryRowContext(ctx, "SELECT data FROM schedules WHERE retired=FALSE AND enabled=TRUE AND next_run_at<=? ORDER BY next_run_at,tenant_id,id LIMIT 1 FOR UPDATE SKIP LOCKED", at).Scan(&raw)
		if errors.Is(e, sql.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		v, e := decodeSchedule(raw)
		if e != nil {
			return e
		}
		scheduled := v.NextRunAt
		future, misfire, e := scheduler.Advance(v.ScheduleDefinition, scheduled, at)
		if e != nil {
			return e
		}
		f := core.ScheduleFiring{InitiatedBy: v.InitiatedBy, ID: core.NewID("firing"), TenantID: v.TenantID, ScheduleID: v.ID, ScheduleVersion: v.Version, TriggerType: "scheduled", ScheduledFor: &scheduled, OccurredAt: at.UTC(), Misfire: misfire}
		if misfire && v.MisfirePolicy == "skip" {
			f.Status = "skipped"
			f.Reason = "misfire"
		} else {
			overlap, e := scheduleOverlap(ctx, tx, v)
			if e != nil {
				return e
			}
			if overlap {
				f.Status = "skipped"
				f.Reason = "overlap"
			}
		}
		if f.Status == "" {
			cfg, e := resolve(ctx, v)
			if e != nil {
				var safe *core.Error
				if !errors.As(e, &safe) || safe.HTTPStatus >= 500 {
					return e
				}
				f.Status = "skipped"
				f.Reason = "configuration_unavailable"
				f.Error = safe
			} else {
				if _, e = tx.ExecContext(ctx, "SAVEPOINT schedule_enqueue"); e != nil {
					return e
				}
				run, e := s.enqueueSchedule(ctx, tx, v, f, cfg)
				if e != nil {
					var safe *core.Error
					if !errors.As(e, &safe) || safe.HTTPStatus >= 500 {
						return e
					}
					if _, rollback := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT schedule_enqueue"); rollback != nil {
						return rollback
					}
					f.Status = "failed"
					f.Reason = "input_rejected"
					f.Error = safe
					if safe.HTTPStatus == 429 {
						f.Status = "skipped"
						f.Reason = "capacity"
					}
				} else {
					f.Status = "submitted"
					f.RunID = run.ID
					f.ConversationID = run.ConversationID
				}
			}
		}
		if e = insertFiring(ctx, tx, f); e != nil {
			return e
		}
		v.NextRunAt = future
		v.LastFiringID = f.ID
		v.Generation++
		v.UpdatedAt = now()
		if e = saveSchedule(ctx, tx, v); e != nil {
			return e
		}
		result = &f
		return nil
	})
	return result, e
}
func (s *Store) TriggerSchedule(ctx context.Context, p core.Principal, id, key string, at time.Time, resolve core.ScheduleConfigResolver) (core.Run, bool, error) {
	var run core.Run
	replay := false
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "trigger-schedule:"+id, key, digest(id))
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			if e = json.Unmarshal(cached, &run); e != nil {
				return e
			}
			if !p.Allows(run.AgentID, run.BindingID) {
				return core.NotFound()
			}
			return nil
		}
		v, e := readSchedule(ctx, tx, p.TenantID, id, true)
		if e != nil {
			return e
		}
		if v.Retired || !p.Allows(v.AgentID, v.BindingID) {
			return core.NotFound()
		}
		if !v.Enabled {
			return core.Conflict("SCHEDULE_DISABLED", "schedule is disabled")
		}
		overlap, e := scheduleOverlap(ctx, tx, v)
		if e != nil {
			return e
		}
		if overlap {
			return core.Conflict("SCHEDULE_OVERLAP", "previous schedule Run is still active")
		}
		cfg, e := resolve(ctx, v)
		if e != nil {
			return e
		}
		f := core.ScheduleFiring{InitiatedBy: p, ID: core.NewID("firing"), TenantID: v.TenantID, ScheduleID: v.ID, ScheduleVersion: v.Version, TriggerType: "manual", OccurredAt: at.UTC(), Status: "submitted"}
		run, e = s.enqueueSchedule(ctx, tx, v, f, cfg)
		if e != nil {
			return e
		}
		f.RunID = run.ID
		f.ConversationID = run.ConversationID
		if e = insertFiring(ctx, tx, f); e != nil {
			return e
		}
		v.LastFiringID = f.ID
		v.Generation++
		v.UpdatedAt = now()
		if e = saveSchedule(ctx, tx, v); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "trigger-schedule:"+id, key, run)
	})
	return run, replay, e
}
func (s *Store) ListScheduleFirings(ctx context.Context, p core.Principal, id string, o core.ListOptions) (core.Page[core.ScheduleFiring], error) {
	out := core.Page[core.ScheduleFiring]{Items: []core.ScheduleFiring{}}
	v, e := readSchedule(ctx, s.db, p.TenantID, id, false)
	if e != nil {
		return out, e
	}
	if !p.Allows(v.AgentID, v.BindingID) {
		return out, core.NotFound()
	}
	cur, e := diagnosticOffset(p.TenantID, id, "schedule-firings", o.Cursor)
	if e != nil {
		return out, e
	}
	n := o.Limit
	if n < 1 || n > 100 {
		n = 20
	}
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM schedule_firings WHERE tenant_id=? AND schedule_id=? ORDER BY order_id LIMIT ? OFFSET ?", p.TenantID, id, n+1, cur.Offset)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var f core.ScheduleFiring
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &f); e != nil {
			return out, e
		}
		out.Items = append(out.Items, f)
	}
	if len(out.Items) > n {
		out.Items = out.Items[:n]
		out.HasMore = true
		out.NextCursor = diagnosticNext(cur, n)
	}
	return out, rows.Err()
}
