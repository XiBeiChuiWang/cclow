package mysql

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *Store) CreateManagementJob(ctx context.Context, p core.Principal, kind, target string, request json.RawMessage, key string) (core.ManagementJob, bool, error) {
	return s.CreateManagementJobWithHash(ctx, p, kind, target, request, key, nil)
}

func (s *Store) CreateManagementJobWithHash(ctx context.Context, p core.Principal, kind, target string, request json.RawMessage, key string, requestHash []byte) (core.ManagementJob, bool, error) {
	var out core.ManagementJob
	if p.TenantID == "" && !p.IsAdmin() {
		return out, false, core.Forbidden()
	}
	replay := false
	if len(request) > 256<<10 || !json.Valid(request) || kind == "" || len(kind) > 64 || len(target) > 2048 {
		return out, false, core.Invalid("INVALID_MANAGEMENT_JOB", "invalid management request")
	}
	hash, e := fingerprint(struct {
		Kind, Target string
		Request      json.RawMessage
	}{kind, target, request})
	if e != nil {
		return out, false, e
	}
	if len(requestHash) == 32 {
		hash = requestHash
	}
	e = s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := reserveScopedKey(ctx, tx, p, managementOperationKey(kind, target), key, hash)
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			replay = true
			return json.Unmarshal(cached, &out)
		}
		if e = lockAdmission(ctx, tx); e != nil {
			return e
		}
		var active, total int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(tenant_id=?),0) FROM management_jobs WHERE status IN ('queued','running','canceling')", p.TenantID).Scan(&total, &active); e != nil {
			return e
		}
		limits, e := s.tenantLimitsTx(ctx, tx, p.TenantID)
		if e != nil {
			return e
		}
		if total >= s.RuntimeLimits().MaxCheckJobs || active >= limits.MaxCheckJobs {
			return core.Capacity("MANAGEMENT_QUEUE_FULL")
		}
		out = core.ManagementJob{Operation: core.Operation{ID: core.NewID("management"), TenantID: p.TenantID, Kind: kind, TargetRef: target, Status: "queued", InitiatedBy: p, CreatedAt: now()}, Request: request}
		if _, e = tx.ExecContext(ctx, "INSERT INTO management_jobs(tenant_id,id,status,created_at,data,request,logs) VALUES(?,?,'queued',?,?,?, '')", p.TenantID, out.ID, out.CreatedAt, jsonData(out.Operation), request); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, managementOperationKey(kind, target), key, out)
	})
	return out, replay, e
}

func scanManagement(row interface{ Scan(...any) error }) (core.ManagementJob, error) {
	var j core.ManagementJob
	var data []byte
	var until sql.NullTime
	var owner sql.NullString
	e := row.Scan(&data, &j.Request, &j.Logs, &owner, &j.Epoch, &until, &j.CancelRequested)
	if e != nil {
		return j, noRows(e)
	}
	e = json.Unmarshal(data, &j.Operation)
	j.Owner = owner.String
	j.LeaseUntil = until.Time
	return j, e
}

const managementColumns = "data,request,logs,lease_owner,epoch,lease_until,cancel_requested"

func (s *Store) GetManagementJob(ctx context.Context, tenant, id string) (core.ManagementJob, error) {
	return scanManagement(s.db.QueryRowContext(ctx, "SELECT "+managementColumns+" FROM management_jobs WHERE tenant_id=? AND id=?", tenant, id))
}
func saveManagement(ctx context.Context, tx *sql.Tx, j core.ManagementJob) error {
	_, e := tx.ExecContext(ctx, "UPDATE management_jobs SET data=?,status=? WHERE tenant_id=? AND id=?", jsonData(j.Operation), j.Status, j.TenantID, j.ID)
	return e
}
func (s *Store) ClaimManagementJob(ctx context.Context, owner string, ttl time.Duration) (*core.ManagementJob, error) {
	var out *core.ManagementJob
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		out = nil
		if e := lockAdmission(ctx, tx); e != nil {
			return e
		}
		// Management commands may have external effects. An expired lease is terminal,
		// never a reason to re-execute the command after a restart.
		rows, e := tx.QueryContext(ctx, "SELECT "+managementColumns+" FROM management_jobs WHERE status IN ('running','canceling') AND lease_until<=UTC_TIMESTAMP(6) FOR UPDATE")
		if e != nil {
			return e
		}
		var lost []core.ManagementJob
		for rows.Next() {
			j, e := scanManagement(rows)
			if e != nil {
				rows.Close()
				return e
			}
			lost = append(lost, j)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, j := range lost {
			at := now()
			j.Status = "needs_attention"
			j.FinishedAt = &at
			j.Error = &core.Error{Code: "MANAGEMENT_RESULT_UNKNOWN", Message: "execution was interrupted; inspect the installed state before submitting a new task", HTTPStatus: 409}
			if e = saveManagement(ctx, tx, j); e != nil {
				return e
			}
		}
		var active int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM management_jobs WHERE status IN ('running','canceling')").Scan(&active); e != nil {
			return e
		}
		if active >= s.RuntimeLimits().MaxActiveChecks {
			return nil
		}
		j, e := scanManagement(tx.QueryRowContext(ctx, "SELECT "+managementColumns+" FROM management_jobs candidate WHERE status='queued' AND (SELECT COUNT(*) FROM management_jobs active WHERE active.tenant_id=candidate.tenant_id AND active.status IN ('running','canceling'))<LEAST(?,COALESCE(NULLIF(CAST(JSON_UNQUOTE(JSON_EXTRACT((SELECT data FROM control_resources c WHERE c.tenant_id=candidate.tenant_id AND c.kind='tenant' AND c.id=candidate.tenant_id),'$.configuration.limits.max_active_checks')) AS UNSIGNED),0),?)) ORDER BY created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED", s.RuntimeLimits().MaxActiveChecks, s.RuntimeLimits().MaxActiveChecks))
		if core.AsError(e).HTTPStatus == 404 {
			return nil
		}
		if e != nil {
			return e
		}
		stamp := now()
		j.Status = "running"
		j.StartedAt = &stamp
		j.Owner = owner
		j.Epoch++
		j.LeaseUntil = stamp.Add(ttl)
		if _, e = tx.ExecContext(ctx, "UPDATE management_jobs SET lease_owner=?,lease_until=?,epoch=? WHERE tenant_id=? AND id=?", owner, j.LeaseUntil, j.Epoch, j.TenantID, j.ID); e != nil {
			return e
		}
		if e = saveManagement(ctx, tx, j); e != nil {
			return e
		}
		out = &j
		return nil
	})
	return out, e
}
func managementFence(ctx context.Context, tx *sql.Tx, j core.ManagementJob) (core.ManagementJob, error) {
	current, e := scanManagement(tx.QueryRowContext(ctx, "SELECT "+managementColumns+" FROM management_jobs WHERE tenant_id=? AND id=? FOR UPDATE", j.TenantID, j.ID))
	if e != nil {
		return current, e
	}
	if current.Status != "running" && current.Status != "canceling" || current.Owner != j.Owner || current.Epoch != j.Epoch || !current.LeaseUntil.After(now()) {
		return current, core.ErrLeaseLost
	}
	return current, nil
}
func (s *Store) RenewManagementJob(ctx context.Context, j core.ManagementJob, ttl time.Duration) (bool, error) {
	var canceled bool
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		current, e := managementFence(ctx, tx, j)
		if e != nil {
			return e
		}
		canceled = current.CancelRequested
		_, e = tx.ExecContext(ctx, "UPDATE management_jobs SET lease_until=? WHERE tenant_id=? AND id=?", now().Add(ttl), j.TenantID, j.ID)
		return e
	})
	return canceled, e
}
func (s *Store) AppendManagementLog(ctx context.Context, j core.ManagementJob, line string) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		current, e := managementFence(ctx, tx, j)
		if e != nil {
			return e
		}
		line = strings.ToValidUTF8(line, "�")
		room := (64 << 10) - len(current.Logs)
		if len(line) > room {
			line = line[:room]
			for !utf8.ValidString(line) {
				line = line[:len(line)-1]
			}
		}
		_, e = tx.ExecContext(ctx, "UPDATE management_jobs SET logs=? WHERE tenant_id=? AND id=?", current.Logs+line, j.TenantID, j.ID)
		return e
	})
}
func (s *Store) CompleteManagementJob(ctx context.Context, j core.ManagementJob, result map[string]any, problem *core.Error) error {
	// Large multi-Skill previews are valid public results. If the bounded
	// envelope is exceeded, finalize the job with an explicit error rather than
	// leaving a running lease whose outcome is actually known.
	if len(jsonData(result)) > 8<<20 {
		result = nil
		problem = core.Invalid("MANAGEMENT_RESULT_TOO_LARGE", "management result exceeds 8 MiB; narrow the imported repository directory")
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		current, e := managementFence(ctx, tx, j)
		if e != nil {
			return e
		}
		at := now()
		current.FinishedAt = &at
		current.Status = "succeeded"
		current.Result = result
		current.Error = problem
		if problem != nil {
			current.Status = "failed"
		}
		if current.CancelRequested {
			current.Status = "canceled"
			current.Result = nil
			current.Error = nil
		}
		return saveManagement(ctx, tx, current)
	})
}
func (s *Store) CancelManagementJob(ctx context.Context, p core.Principal, id, key string) (core.ManagementJob, bool, error) {
	var out core.ManagementJob
	if p.TenantID == "" && !p.IsAdmin() {
		return out, false, core.Forbidden()
	}
	dup := false
	e := s.transaction(ctx, func(tx *sql.Tx) error {
		cached, e := reserveScopedKey(ctx, tx, p, "cancel-management:"+id, key, digest(id))
		if e != nil {
			return e
		}
		if len(cached) > 0 {
			dup = true
			return json.Unmarshal(cached, &out)
		}
		out, e = scanManagement(tx.QueryRowContext(ctx, "SELECT "+managementColumns+" FROM management_jobs WHERE tenant_id=? AND id=? FOR UPDATE", p.TenantID, id))
		if e != nil {
			return e
		}
		if out.Status == "queued" {
			at := now()
			out.Status = "canceled"
			out.FinishedAt = &at
		} else if out.Status == "running" {
			out.Status = "canceling"
		}
		if out.Status == "canceling" || out.Status == "canceled" {
			if _, e = tx.ExecContext(ctx, "UPDATE management_jobs SET cancel_requested=TRUE WHERE tenant_id=? AND id=?", p.TenantID, id); e != nil {
				return e
			}
		}
		if e = saveManagement(ctx, tx, out); e != nil {
			return e
		}
		return saveKey(ctx, tx, p, "cancel-management:"+id, key, out)
	})
	return out, dup, e
}
func (s *Store) ListManagementJobs(ctx context.Context, tenant string, o core.ListOptions) (core.Page[core.ManagementJob], error) {
	out := core.Page[core.ManagementJob]{Items: []core.ManagementJob{}}
	cur, e := listCursor(tenant, "management-jobs", o)
	if e != nil {
		return out, e
	}
	limit := o.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	q := "SELECT " + managementColumns + " FROM management_jobs WHERE tenant_id=?"
	args := []any{tenant}
	if o.Status != "" {
		q += " AND status=?"
		args = append(args, o.Status)
	}
	if o.Kind != "" {
		q += " AND JSON_UNQUOTE(JSON_EXTRACT(data,'$.kind'))=?"
		args = append(args, o.Kind)
	}
	if cur.ID != "" {
		q += " AND (created_at<? OR (created_at=? AND id<?))"
		args = append(args, cur.At, cur.At, cur.ID)
	}
	q += " ORDER BY created_at DESC,id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, e := s.db.QueryContext(ctx, q, args...)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		j, e := scanManagement(rows)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, j)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if len(out.Items) > limit {
		out.HasMore = true
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		out.NextCursor = nextCursor(cur, last.CreatedAt, last.ID)
	}
	return out, nil
}

func managementOperationKey(kind, target string) string {
	return "management:" + hex.EncodeToString(digest(kind+"\x00"+target))
}
func (s *Store) LookupManagementJobRequest(ctx context.Context, p core.Principal, kind, target, key string, hash []byte) (core.ManagementJob, bool, error) {
	raw, found, e := s.LookupRequest(ctx, p, managementOperationKey(kind, target), key, hash)
	var job core.ManagementJob
	if e != nil || !found {
		return job, found, e
	}
	e = json.Unmarshal(raw, &job)
	return job, true, e
}

// WithManagementPublication serializes publication with cancellation and lease
// recovery. publish must use its own durable idempotency key because database
// deadlock recovery may call it again; it must not execute installation commands.
func (s *Store) WithManagementPublication(ctx context.Context, j core.ManagementJob, publish func() error) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		current, e := managementFence(ctx, tx, j)
		if e != nil {
			return e
		}
		if current.CancelRequested {
			return context.Canceled
		}
		return publish()
	})
}

// ErrManagementPublicationUncertain marks a completed side effect with an
// unconfirmed commit. Its lease must expire through normal recovery.
var ErrManagementPublicationUncertain = errors.New("management publication commit outcome is uncertain")

// CompleteManagementPublication keeps cancellation fenced until the successful
// publication and the job's terminal state are visible. The callback must do
// only the final local publication and is never retried.
func (s *Store) CompleteManagementPublication(ctx context.Context, j core.ManagementJob, result map[string]any, publish func() error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := managementFence(ctx, tx, j)
	if err != nil {
		return err
	}
	if current.CancelRequested {
		return context.Canceled
	}
	finished := now()
	current.Status = "succeeded"
	current.Result = result
	current.FinishedAt = &finished
	if err = saveManagement(ctx, tx, current); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = publish(); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("%w: %w", ErrManagementPublicationUncertain, err)
	}
	return nil
}
