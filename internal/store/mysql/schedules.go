package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/scheduler"
	driver "github.com/go-sql-driver/mysql"
	"time"
)

type persistedSchedule struct {
	core.Schedule
	Scope            core.ScheduleScope `json:"_scope"`
	AllowTenantFiles bool               `json:"_allow_tenant_files"`
}

func scheduleData(v core.Schedule) []byte {
	return jsonData(persistedSchedule{v, v.Scope, v.AllowTenantFiles})
}
func decodeSchedule(raw []byte) (core.Schedule, error) {
	var v persistedSchedule
	e := json.Unmarshal(raw, &v)
	v.Schedule.Scope = v.Scope
	v.Schedule.AllowTenantFiles = v.AllowTenantFiles
	return v.Schedule, e
}
func readSchedule(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, tenant, id string, lock bool) (core.Schedule, error) {
	query := "SELECT data FROM schedules WHERE tenant_id=? AND id=?"
	if lock {
		query += " FOR UPDATE"
	}
	var raw []byte
	e := q.QueryRowContext(ctx, query, tenant, id).Scan(&raw)
	if e != nil {
		return core.Schedule{}, noRows(e)
	}
	return decodeSchedule(raw)
}
func saveSchedule(ctx context.Context, tx *sql.Tx, v core.Schedule) error {
	_, e := tx.ExecContext(ctx, "UPDATE schedules SET enabled=?,retired=?,next_run_at=?,data=? WHERE tenant_id=? AND id=?", v.Enabled, v.Retired, v.NextRunAt, scheduleData(v), v.TenantID, v.ID)
	return e
}
func (s *Store) GetSchedule(ctx context.Context, p core.Principal, id string) (core.Schedule, error) {
	v, e := readSchedule(ctx, s.db, p.TenantID, id, false)
	if e == nil && (v.Retired || !p.Allows(v.AgentID, v.BindingID)) {
		return core.Schedule{}, core.NotFound()
	}
	return v, e
}
func validateScheduleTarget(ctx context.Context, tx *sql.Tx, p core.Principal, d core.ScheduleDefinition, cfg core.AgentConfig, allowTenantFiles bool) error {
	if cfg.TenantID != p.TenantID || d.AgentID != cfg.AgentID || d.BindingID != cfg.BindingID || !p.Allows(cfg.AgentID, cfg.BindingID) {
		return core.NotFound()
	}
	for _, target := range []struct{ kind, id string }{{"agents", d.AgentID}, {"channel-bindings", d.BindingID}} {
		var raw []byte
		e := tx.QueryRowContext(ctx, "SELECT data FROM control_resources WHERE tenant_id=? AND kind=? AND id=?", p.TenantID, target.kind, target.id).Scan(&raw)
		if e == sql.ErrNoRows {
			continue
		}
		if e != nil {
			return e
		}
		var resource core.ControlResource
		if e = json.Unmarshal(raw, &resource); e != nil {
			return e
		}
		if resource.Retired {
			return core.NotFound()
		}
		if target.kind == "channel-bindings" {
			var live struct {
				AgentID         string   `json:"agent_id"`
				AllowedAgentIDs []string `json:"allowed_agent_ids"`
				Disabled        bool     `json:"disabled"`
			}
			json.Unmarshal(resource.Body, &live)
			if live.Disabled {
				return core.Conflict("BINDING_DISABLED", "schedule binding is disabled")
			}
			allowed := live.AgentID == d.AgentID
			for _, id := range live.AllowedAgentIDs {
				if id == d.AgentID {
					allowed = true
				}
			}
			if !allowed {
				return core.NotFound()
			}
		}
	}
	if _, e := cfg.ResolveDelivery(d.DeliveryEndpointID, nil); e != nil {
		return e
	}
	if d.ConversationPolicy.Type == "existing" {
		c, e := readScheduleConversation(ctx, tx, p.TenantID, d.ConversationPolicy.ConversationID)
		if e != nil {
			return e
		}
		if c.AgentID != d.AgentID || c.BindingID != d.BindingID {
			return core.Conflict("SCHEDULE_TARGET_MISMATCH", "conversation must match schedule Agent and binding")
		}
		if c.Status != "active" {
			return core.Conflict("CONVERSATION_ARCHIVED", "conversation is archived")
		}
	}
	for _, b := range d.InputTemplate.Content {
		if b.Type != "file_ref" {
			continue
		}
		f, e := readInputFile(ctx, tx, p.TenantID, b.FileID, true)
		if e != nil {
			return e
		}
		if f.State != "ready" || !inputFileVisible(f, p, allowTenantFiles) || f.BindingID != "" && (f.BindingID != cfg.BindingID || f.AgentID != cfg.AgentID) {
			return core.NotFound()
		}
	}
	return nil
}
func readScheduleConversation(ctx context.Context, tx *sql.Tx, tenant, id string) (core.Conversation, error) {
	var raw []byte
	e := tx.QueryRowContext(ctx, "SELECT data FROM conversations WHERE tenant_id=? AND id=?", tenant, id).Scan(&raw)
	var c core.Conversation
	if e != nil {
		return c, noRows(e)
	}
	e = json.Unmarshal(raw, &c)
	return c, e
}
func setScheduleFileRefs(ctx context.Context, tx *sql.Tx, v core.Schedule) error {
	if _, e := tx.ExecContext(ctx, "DELETE FROM schedule_file_refs WHERE tenant_id=? AND schedule_id=?", v.TenantID, v.ID); e != nil {
		return e
	}
	if v.Retired {
		return nil
	}
	seen := map[string]bool{}
	for _, b := range v.InputTemplate.Content {
		if b.Type != "file_ref" || seen[b.FileID] {
			continue
		}
		seen[b.FileID] = true
		if _, e := tx.ExecContext(ctx, "INSERT INTO schedule_file_refs(tenant_id,schedule_id,file_id) VALUES(?,?,?)", v.TenantID, v.ID, b.FileID); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) CreateSchedule(ctx context.Context, p core.Principal, d core.ScheduleDefinition, key string, cfg core.AgentConfig, allowTenantFiles bool, at time.Time) (core.Schedule, bool, error) {
	var out core.Schedule
	replay := false
	var e error
	d, e = scheduler.Normalize(d, at, 1)
	if e != nil {
		return out, false, e
	}
	hash, e := fingerprint(d)
	if e != nil {
		return out, false, e
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		if e := lockControl(ctx, tx); e != nil {
			return e
		}
		cached, e := s.reserveKey(ctx, tx, p, "create-schedule", key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &out)
		}
		if e = s.admitSchedule(ctx, tx, p.TenantID, d, false); e != nil {
			return e
		}
		if e = validateScheduleTarget(ctx, tx, p, d, cfg, allowTenantFiles); e != nil {
			return e
		}
		next, e := scheduler.Next(d, at)
		if e != nil {
			return e
		}
		stamp := now()
		out = core.Schedule{ScheduleDefinition: d, TenantID: p.TenantID, Version: 1, Generation: 1, NextRunAt: next, InitiatedBy: p, CreatedAt: stamp, UpdatedAt: stamp, Scope: core.ScheduleScope{AllowedAgentIDs: p.AllowedAgentIDs, AllowedBindingIDs: p.AllowedBindingIDs}, AllowTenantFiles: allowTenantFiles}
		_, e = tx.ExecContext(ctx, "INSERT INTO schedules(tenant_id,id,enabled,retired,next_run_at,data) VALUES(?,?,?,FALSE,?,?)", out.TenantID, out.ID, out.Enabled, out.NextRunAt, scheduleData(out))
		if e != nil {
			var duplicate *driver.MySQLError
			if errors.As(e, &duplicate) && duplicate.Number == 1062 {
				return core.Conflict("SCHEDULE_EXISTS", "schedule id already exists")
			}
			return e
		}
		if e = setScheduleFileRefs(ctx, tx, out); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO schedule_revisions(tenant_id,schedule_id,version,data) VALUES(?,?,?,?)", out.TenantID, out.ID, out.Version, scheduleData(out)); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "create-schedule", key, out)
	})
	return out, replay, e
}
func (s *Store) UpdateSchedule(ctx context.Context, p core.Principal, id, expected, key string, d core.ScheduleDefinition, cfg core.AgentConfig, allowTenantFiles, retired bool, at time.Time, requestHashes ...[]byte) (core.Schedule, bool, error) {
	var out core.Schedule
	replay := false
	var e error
	if !retired {
		d, e = scheduler.Normalize(d, at, 1)
		if e != nil {
			return out, false, e
		}
	}
	hash, e := fingerprint(struct {
		Definition core.ScheduleDefinition
		Expected   string
		Retired    bool
	}{d, expected, retired})
	if e != nil {
		return out, false, e
	}
	if len(requestHashes) > 0 && len(requestHashes[0]) == 32 {
		hash = requestHashes[0]
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		if e := lockControl(ctx, tx); e != nil {
			return e
		}
		cached, e := s.reserveKey(ctx, tx, p, "update-schedule:"+id, key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &out)
		}
		old, e := readSchedule(ctx, tx, p.TenantID, id, true)
		if e != nil {
			return e
		}
		if old.Retired || !p.Allows(old.AgentID, old.BindingID) {
			return core.NotFound()
		}
		if expected == "" {
			return core.Precondition(true)
		}
		if expected != old.ETag() {
			return core.Precondition(false)
		}
		if d.ID != id {
			return core.Invalid("IMMUTABLE_ID", "schedule identity cannot change")
		}
		out = old
		out.ScheduleDefinition = d
		out.Version++
		out.Generation++
		out.UpdatedAt = now()
		out.Retired = retired
		out.InitiatedBy = p
		out.Scope = core.ScheduleScope{AllowedAgentIDs: p.AllowedAgentIDs, AllowedBindingIDs: p.AllowedBindingIDs}
		out.AllowTenantFiles = allowTenantFiles
		if retired {
			out.Enabled = false
		} else {
			if e = s.admitSchedule(ctx, tx, p.TenantID, d, true); e != nil {
				return e
			}
			if e = validateScheduleTarget(ctx, tx, p, d, cfg, allowTenantFiles); e != nil {
				return e
			}
			if old.Trigger != d.Trigger || old.Timezone != d.Timezone || !old.Enabled && d.Enabled {
				out.NextRunAt, e = scheduler.Next(d, at)
				if e != nil {
					return e
				}
			}
		}
		if e = setScheduleFileRefs(ctx, tx, out); e != nil {
			return e
		}
		if e = saveSchedule(ctx, tx, out); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO schedule_revisions(tenant_id,schedule_id,version,data) VALUES(?,?,?,?)", out.TenantID, out.ID, out.Version, scheduleData(out)); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "update-schedule:"+id, key, out)
	})
	return out, replay, e
}
func (s *Store) ListSchedules(ctx context.Context, p core.Principal, o core.ListOptions, enabled *bool) (core.Page[core.Schedule], error) {
	out := core.Page[core.Schedule]{Items: []core.Schedule{}}
	cur, e := listCursor(p.TenantID, "schedules", o)
	if e != nil {
		return out, e
	}
	query := "SELECT data FROM schedules WHERE tenant_id=? AND retired=FALSE"
	args := []any{p.TenantID}
	if enabled != nil {
		query += " AND enabled=?"
		args = append(args, *enabled)
	}
	if o.AgentID != "" {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.agent_id'))=?"
		args = append(args, o.AgentID)
	}
	if o.BindingID != "" {
		query += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.binding_id'))=?"
		args = append(args, o.BindingID)
	}
	if cur.ID != "" {
		query += " AND id>?"
		args = append(args, cur.ID)
	}
	query, args = constrainList(query, args, o)
	n := o.Limit
	if n < 1 || n > 100 {
		n = 20
	}
	query += " ORDER BY id LIMIT ?"
	args = append(args, n+1)
	rows, e := s.db.QueryContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		v, e := decodeSchedule(raw)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, v)
	}
	if len(out.Items) > n {
		out.Items = out.Items[:n]
		out.HasMore = true
		last := out.Items[n-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, rows.Err()
}
func (s *Store) ScheduleTargets(ctx context.Context, tenant string) ([]core.Schedule, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT data FROM schedules WHERE tenant_id=? AND retired=FALSE", tenant)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []core.Schedule{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		v, e := decodeSchedule(raw)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetScheduleForMutation permits authenticated idempotent retirement replays.
func (s *Store) GetScheduleForMutation(ctx context.Context, p core.Principal, id string) (core.Schedule, error) {
	v, e := readSchedule(ctx, s.db, p.TenantID, id, false)
	if e == nil && !p.Allows(v.AgentID, v.BindingID) {
		return core.Schedule{}, core.NotFound()
	}
	return v, e
}

func (s *Store) admitSchedule(ctx context.Context, tx *sql.Tx, tenant string, d core.ScheduleDefinition, existing bool) error {
	if e := lockAdmission(ctx, tx); e != nil {
		return e
	}
	limits, e := s.tenantLimitsTx(ctx, tx, tenant)
	if e != nil {
		return e
	}
	if d.Trigger.Type == "interval" && d.Trigger.IntervalSeconds < limits.MinIntervalSeconds {
		return core.Invalid("SCHEDULE_INTERVAL_TOO_SHORT", "schedule interval is below tenant minimum")
	}
	if existing {
		return nil
	}
	var total, local int
	if e = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(tenant_id=?),0) FROM schedules WHERE retired=FALSE", tenant).Scan(&total, &local); e != nil {
		return e
	}
	if total >= s.RuntimeLimits().MaxSchedules || local >= limits.MaxSchedules {
		return core.Capacity("SCHEDULE_LIMIT")
	}
	return nil
}
