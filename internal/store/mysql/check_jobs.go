package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"time"
)

func (s *Store) CreateCheck(ctx context.Context, p core.Principal, resource core.ControlResource, command core.CheckCommand, cfg core.AgentConfig, key string) (core.Operation, bool, error) {
	var op core.Operation
	replay := false
	hash, e := fingerprint(command)
	if e != nil {
		return op, false, e
	}
	operation := "check:" + resource.Kind + ":" + resource.ID
	if resource.Scope == core.ScopePlatform {
		operation = "check:platform:" + resource.Kind + ":" + resource.ID
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, operation, key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &op)
		}
		if (resource.TenantID != p.TenantID && !(p.IsAdmin() && resource.Scope == core.ScopePlatform && resource.Kind == "model-profiles" && cfg.TenantID == p.TenantID)) || resource.Retired {
			return core.NotFound()
		}
		if e = lockAdmission(ctx, tx); e != nil {
			return e
		}
		limits, e := s.tenantLimitsTx(ctx, tx, p.TenantID)
		if e != nil {
			return e
		}
		var count, total int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(tenant_id=?),0) FROM check_jobs WHERE status IN ('queued','running')", p.TenantID).Scan(&total, &count); e != nil {
			return e
		}
		if total >= s.RuntimeLimits().MaxCheckJobs || count >= limits.MaxCheckJobs {
			return core.Capacity("CHECK_QUEUE_FULL")
		}
		at := now()
		kind := "resource_check"
		if resource.Kind == "skills" {
			kind = "skill_refresh"
		}
		target := "/admin/v1/tenants/" + p.TenantID + "/" + resource.Kind + "/" + resource.ID
		if resource.Scope == core.ScopePlatform {
			target = "/admin/v1/model-profiles/" + resource.ID
		}
		op = core.Operation{ID: core.NewID("operation"), TenantID: p.TenantID, Kind: kind, TargetRef: target, Status: "queued", InitiatedBy: p, CreatedAt: at}
		job := core.CheckJob{Operation: op, Resource: resource, Command: command, Config: cfg}
		if _, e = tx.ExecContext(ctx, "INSERT INTO async_operations(tenant_id,id,conversation_id,created_at,data) VALUES(?,?,'',?,?)", p.TenantID, op.ID, at, jsonData(op)); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO check_jobs(tenant_id,id,status,created_at,private_snapshot) VALUES(?,?,'queued',?,?)", p.TenantID, op.ID, at, jsonData(job)); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, operation, key, op)
	})
	return op, replay, e
}
func (s *Store) ClaimCheck(ctx context.Context, owner string, ttl time.Duration) (*core.CheckJob, error) {
	var out *core.CheckJob
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		out = nil
		if e := lockAdmission(ctx, tx); e != nil {
			return e
		}
		var active int
		if e := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM check_jobs WHERE status='running' AND lease_until>UTC_TIMESTAMP(6)").Scan(&active); e != nil {
			return e
		}
		if active >= s.RuntimeLimits().MaxActiveChecks {
			return nil
		}
		var raw []byte
		var tenant, id string
		var epoch int64
		var attempts int
		var canceled bool
		e := tx.QueryRowContext(ctx, "SELECT tenant_id,id,private_snapshot,epoch,attempts,cancel_requested FROM check_jobs candidate WHERE (status='queued' OR (status='running' AND lease_until<=UTC_TIMESTAMP(6))) AND (SELECT COUNT(*) FROM check_jobs active WHERE active.tenant_id=candidate.tenant_id AND active.status='running' AND active.lease_until>UTC_TIMESTAMP(6))<LEAST(?,COALESCE(NULLIF(CAST(JSON_UNQUOTE(JSON_EXTRACT((SELECT data FROM control_resources c WHERE c.tenant_id=candidate.tenant_id AND c.kind='tenant' AND c.id=candidate.tenant_id),'$.configuration.limits.max_active_checks')) AS UNSIGNED),0),?)) ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED", s.RuntimeLimits().MaxActiveChecks, s.RuntimeLimits().MaxActiveChecks).Scan(&tenant, &id, &raw, &epoch, &attempts, &canceled)
		if errors.Is(e, sql.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		var job core.CheckJob
		if e = json.Unmarshal(raw, &job); e != nil {
			return e
		}
		job.Operation, e = readAsyncOperation(ctx, tx, tenant, id)
		if e != nil {
			return e
		}
		if canceled {
			job.Operation.Status = "canceled"
			at := now()
			job.Operation.FinishedAt = &at
			if e = saveAsyncOperation(ctx, tx, job.Operation); e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, "UPDATE check_jobs SET status='canceled',lease_owner=NULL,lease_until=NULL WHERE tenant_id=? AND id=?", tenant, id)
			return e
		}
		if attempts >= 3 {
			at := now()
			job.Operation.Status = "failed"
			job.Operation.FinishedAt = &at
			job.Operation.Error = &core.Error{Code: "CHECK_RECOVERY_EXHAUSTED", Message: "check interrupted repeatedly; submit a new check", HTTPStatus: 503, Stage: "check"}
			if e = saveAsyncOperation(ctx, tx, job.Operation); e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, "UPDATE check_jobs SET status='failed',lease_owner=NULL,lease_until=NULL WHERE tenant_id=? AND id=?", tenant, id)
			return e
		}
		job.Owner = owner
		job.Epoch = epoch + 1
		job.Attempt = attempts + 1
		job.LeaseUntil = now().Add(ttl)
		job.CancelRequested = false
		stamp := now()
		job.Operation.Status = "running"
		if job.Operation.StartedAt == nil {
			job.Operation.StartedAt = &stamp
		}
		if _, e = tx.ExecContext(ctx, "UPDATE check_jobs SET status='running',lease_owner=?,lease_until=?,epoch=?,attempts=? WHERE tenant_id=? AND id=?", owner, job.LeaseUntil, job.Epoch, job.Attempt, tenant, id); e != nil {
			return e
		}
		if e = saveAsyncOperation(ctx, tx, job.Operation); e != nil {
			return e
		}
		out = &job
		return nil
	})
	return out, e
}
func readAsyncOperation(ctx context.Context, tx *sql.Tx, tenant, id string) (core.Operation, error) {
	var raw []byte
	var op core.Operation
	e := tx.QueryRowContext(ctx, "SELECT data FROM async_operations WHERE tenant_id=? AND id=? FOR UPDATE", tenant, id).Scan(&raw)
	if e != nil {
		return op, noRows(e)
	}
	e = json.Unmarshal(raw, &op)
	return op, e
}
func saveAsyncOperation(ctx context.Context, tx *sql.Tx, op core.Operation) error {
	_, e := tx.ExecContext(ctx, "UPDATE async_operations SET data=? WHERE tenant_id=? AND id=?", jsonData(op), op.TenantID, op.ID)
	return e
}
func (s *Store) RenewCheck(ctx context.Context, j core.CheckJob, ttl time.Duration) (bool, error) {
	var canceled bool
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		var owner, status string
		var epoch int64
		var until sql.NullTime
		e := tx.QueryRowContext(ctx, "SELECT status,COALESCE(lease_owner,''),epoch,lease_until,cancel_requested FROM check_jobs WHERE tenant_id=? AND id=? FOR UPDATE", j.Operation.TenantID, j.Operation.ID).Scan(&status, &owner, &epoch, &until, &canceled)
		if e != nil {
			return noRows(e)
		}
		if status != "running" || owner != j.Owner || epoch != j.Epoch || !until.Valid || !until.Time.After(now()) {
			return core.ErrLeaseLost
		}
		_, e = tx.ExecContext(ctx, "UPDATE check_jobs SET lease_until=? WHERE tenant_id=? AND id=?", now().Add(ttl), j.Operation.TenantID, j.Operation.ID)
		return e
	})
	return canceled, e
}
func (s *Store) CompleteCheck(ctx context.Context, j core.CheckJob, result map[string]any, problem *core.Error) error {
	if len(jsonData(result)) > 256<<10 {
		return core.Invalid("CHECK_RESULT_TOO_LARGE", "check result exceeds 256 KiB")
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var owner, status string
		var epoch int64
		var until sql.NullTime
		var canceled bool
		e := tx.QueryRowContext(ctx, "SELECT status,COALESCE(lease_owner,''),epoch,lease_until,cancel_requested FROM check_jobs WHERE tenant_id=? AND id=? FOR UPDATE", j.Operation.TenantID, j.Operation.ID).Scan(&status, &owner, &epoch, &until, &canceled)
		if e != nil {
			return noRows(e)
		}
		if status != "running" || owner != j.Owner || epoch != j.Epoch || !until.Valid || !until.Time.After(now()) {
			return core.ErrLeaseLost
		}
		op, e := readAsyncOperation(ctx, tx, j.Operation.TenantID, j.Operation.ID)
		if e != nil {
			return e
		}
		at := now()
		op.FinishedAt = &at
		op.Status = "succeeded"
		op.Result = result
		op.Error = problem
		if problem != nil {
			op.Status = "failed"
		}
		if canceled {
			op.Status = "canceled"
			op.Result = nil
			op.Error = nil
		}
		if e = saveAsyncOperation(ctx, tx, op); e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "UPDATE check_jobs SET status=?,lease_owner=NULL,lease_until=NULL WHERE tenant_id=? AND id=?", op.Status, op.TenantID, op.ID)
		return e
	})
}
func (s *Store) CancelCheck(ctx context.Context, p core.Principal, id, key string) (core.Operation, bool, error) {
	var op core.Operation
	replay := false
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := s.reserveKey(ctx, tx, p, "cancel-check:"+id, key, digest(id))
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &op)
		}
		var status string
		if e = tx.QueryRowContext(ctx, "SELECT status FROM check_jobs WHERE tenant_id=? AND id=? FOR UPDATE", p.TenantID, id).Scan(&status); e != nil {
			return noRows(e)
		}
		op, e = readAsyncOperation(ctx, tx, p.TenantID, id)
		if e != nil {
			return e
		}
		if status == "queued" {
			at := now()
			op.Status = "canceled"
			op.FinishedAt = &at
			if _, e = tx.ExecContext(ctx, "UPDATE check_jobs SET status='canceled',cancel_requested=TRUE WHERE tenant_id=? AND id=?", p.TenantID, id); e != nil {
				return e
			}
		} else if status == "running" {
			op.Status = "canceling"
			if _, e = tx.ExecContext(ctx, "UPDATE check_jobs SET cancel_requested=TRUE WHERE tenant_id=? AND id=?", p.TenantID, id); e != nil {
				return e
			}
		}
		if e = saveAsyncOperation(ctx, tx, op); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "cancel-check:"+id, key, op)
	})
	return op, replay, e
}
func (s *Store) GetCapabilityCache(ctx context.Context, tenant, kind, id string) (core.CapabilityCache, error) {
	var raw []byte
	var c core.CapabilityCache
	e := s.db.QueryRowContext(ctx, "SELECT data FROM capability_cache WHERE tenant_id=? AND kind=? AND resource_id=?", tenant, kind, id).Scan(&raw)
	if e != nil {
		return c, noRows(e)
	}
	e = json.Unmarshal(raw, &c)
	return c, e
}

// Capability publication is fenced just like the public Operation result.
func (s *Store) PutCheckCapabilityCache(ctx context.Context, j core.CheckJob, c core.CapabilityCache) error {
	if c.TenantID != j.Resource.TenantID || c.Kind != j.Resource.Kind || c.ResourceID != j.Resource.ID || c.ResourceRevision != j.Resource.RevisionID {
		return core.NotFound()
	}
	if len(c.Data) > 8<<20 {
		return core.Invalid("CAPABILITY_CACHE_TOO_LARGE", "capability cache exceeds 8 MiB")
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		var owner, status string
		var epoch int64
		var until sql.NullTime
		var canceled bool
		e := tx.QueryRowContext(ctx, "SELECT status,COALESCE(lease_owner,''),epoch,lease_until,cancel_requested FROM check_jobs WHERE tenant_id=? AND id=? FOR UPDATE", j.Operation.TenantID, j.Operation.ID).Scan(&status, &owner, &epoch, &until, &canceled)
		if e != nil {
			return noRows(e)
		}
		if status != "running" || owner != j.Owner || epoch != j.Epoch || !until.Valid || !until.Time.After(now()) || canceled {
			return core.ErrLeaseLost
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO capability_cache(tenant_id,kind,resource_id,data) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE data=VALUES(data)", c.TenantID, c.Kind, c.ResourceID, jsonData(c))
		return e
	})
}
