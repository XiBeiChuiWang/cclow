package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

var _ application.ScheduleLeader = (*Store)(nil)

type scheduleDispatcher struct{ conn *sql.Conn }

func (s *Store) WithScheduleLeadership(ctx context.Context, dispatch func(application.ScheduleDispatcher) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	digest := sha256.Sum256([]byte(s.database))
	lock := "cclow:schedules:" + hex.EncodeToString(digest[:16])
	var owned sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?,0)", lock).Scan(&owned); err != nil {
		return err
	}
	if !owned.Valid {
		return errors.New("schedule leadership lock unavailable")
	}
	if owned.Int64 == 0 {
		return nil
	}
	defer func() {
		release, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(release, "DO RELEASE_LOCK(?)", lock); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	// All scanning and dispatch transactions use this same MySQL session.
	return dispatch(scheduleDispatcher{conn: conn})
}

func (d scheduleDispatcher) DatabaseTime(ctx context.Context) (time.Time, error) {
	return dbTime(ctx, d.conn)
}

func (d scheduleDispatcher) DispatchSchedule(ctx context.Context, recoveryCutoff time.Time) (bool, error) {
	return scheduleTransaction(ctx, d.conn, func(tx *sql.Tx) (bool, error) {
		now, err := dbTime(ctx, tx)
		if err != nil {
			return false, err
		}
		s, err := scanSchedule(tx.QueryRowContext(ctx, "SELECT "+scheduleFields+`
			FROM schedules WHERE enabled=TRUE AND next_fire_at<=? AND `+activeSchedule+` ORDER BY next_fire_at,tenant_id,id LIMIT 1 FOR UPDATE`, now))
		if errors.Is(err, domain.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		slot := *s.NextFireAt
		basis := slot
		reason := ""
		if slot.Before(recoveryCutoff) {
			reason, basis = "missed_while_offline", now
		}
		next, err := application.NextScheduleFire(s.Cron, s.Timezone, basis)
		switch {
		case errors.Is(err, domain.ErrInvalid):
			if _, err = tx.ExecContext(ctx, `UPDATE schedules SET enabled=FALSE,next_fire_at=NULL,version=version+1,updated_at=?
				WHERE tenant_id=? AND id=?`, now, s.Tenant, s.ID); err != nil {
				return false, err
			}
			reason = "invalid_schedule"
		case err != nil:
			return false, err
		default:
			if _, err = tx.ExecContext(ctx, "UPDATE schedules SET next_fire_at=? WHERE tenant_id=? AND id=?", next, s.Tenant, s.ID); err != nil {
				return false, err
			}
		}
		key := requestKeyDigest(slot.UTC().Format(time.RFC3339Nano))
		if _, err = firingByKey(ctx, tx, s.Tenant, s.ID, "scheduled", key); err == nil {
			return true, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return false, err
		}
		if reason == "" {
			reason, err = scheduleBlockReason(ctx, tx, s)
			if err != nil {
				return false, err
			}
		}
		if s.Personal != nil && (reason == "user_disabled" || reason == "binding_unavailable") {
			if _, err := tx.ExecContext(ctx, `UPDATE schedules SET enabled=FALSE,next_fire_at=NULL,pause_reason=?,version=version+1,updated_at=?
				WHERE tenant_id=? AND id=?`, reason, now, s.Tenant, s.ID); err != nil {
				return false, err
			}
		}
		_, err = createScheduleFiring(ctx, tx, s, slot, now, "scheduled", key, reason)
		return err == nil, err
	})
}

func scheduleBlockReason(ctx context.Context, tx *sql.Tx, s domain.Schedule) (string, error) {
	if err := enabledScheduleProject(ctx, tx, s.Tenant); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "project_unavailable", nil
		}
		return "", err
	}
	if _, err := enabledAgent(ctx, tx, s.Tenant, s.AgentID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "agent_unavailable", nil
		}
		return "", err
	}
	if s.Personal != nil {
		switch err := personalIdentityEnabled(ctx, tx, s.Tenant, *s.Personal); {
		case errors.Is(err, domain.ErrUserDisabled):
			return "user_disabled", nil
		case errors.Is(err, domain.ErrUnauthorized):
			return "binding_unavailable", nil
		case err != nil:
			return "", err
		}
	}
	return "", nil
}

func (s *Store) TrialSchedule(ctx context.Context, tenant, id, requestKey string) (domain.ScheduleFiring, error) {
	if requestKey == "" || len(requestKey) > 128 {
		return domain.ScheduleFiring{}, domain.ErrInvalid
	}
	return scheduleTransaction(ctx, s.db, func(tx *sql.Tx) (domain.ScheduleFiring, error) {
		plan, err := lockSchedule(ctx, tx, tenant, id)
		if err != nil {
			return domain.ScheduleFiring{}, err
		}
		if plan.Personal != nil {
			return domain.ScheduleFiring{}, fmt.Errorf("%w: 个人计划按创建人的授权执行，请在原私聊发起请求", domain.ErrConflict)
		}
		key := requestKeyDigest(requestKey)
		if prior, err := firingByKey(ctx, tx, tenant, id, "manual", key); err == nil || !errors.Is(err, domain.ErrNotFound) {
			return prior, err
		}
		reason, err := scheduleBlockReason(ctx, tx, plan)
		if err != nil {
			return domain.ScheduleFiring{}, err
		}
		if reason != "" {
			return domain.ScheduleFiring{}, fmt.Errorf("%w: %s", domain.ErrConflict, reason)
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return domain.ScheduleFiring{}, err
		}
		return createScheduleFiring(ctx, tx, plan, now, now, "manual", key, "")
	})
}

func createScheduleFiring(ctx context.Context, tx *sql.Tx, plan domain.Schedule, slot, now time.Time, trigger string, key []byte, reason string) (domain.ScheduleFiring, error) {
	firing := domain.ScheduleFiring{ID: newID("fire"), ScheduleID: plan.ID, ScheduledAt: slot, Trigger: trigger, Status: "skipped", Reason: reason}
	if reason == "" {
		run, err := enqueueScheduledRun(ctx, tx, plan, firing, now)
		if err != nil {
			return domain.ScheduleFiring{}, err
		}
		firing.Status, firing.RunID, firing.RunStatus = "queued", run.ID, run.Status
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO schedule_firings (tenant_id,schedule_id,id,scheduled_at,trigger_type,trigger_key,status,reason,run_id)
		VALUES (?,?,?,?,?,?,?,?,NULLIF(?,''))`, plan.Tenant, plan.ID, firing.ID, slot, trigger, key, firing.Status, reason, firing.RunID)
	return firing, err
}

func enqueueScheduledRun(ctx context.Context, tx *sql.Tx, plan domain.Schedule, firing domain.ScheduleFiring, now time.Time) (domain.Run, error) {
	conv := conversationRow{Conversation: domain.Conversation{
		ID: newID("conv"), Tenant: plan.Tenant, App: "schedule:" + plan.ID, Subject: "service", AgentID: plan.AgentID, CreatedAt: now,
	}}
	if err := insertConversation(ctx, tx, conv.Conversation); err != nil {
		return domain.Run{}, err
	}
	zone, err := time.LoadLocation(plan.Timezone)
	if err != nil {
		return domain.Run{}, err
	}
	timing := firing.ScheduledAt.In(zone).Format("2006-01-02 15:04 -07:00")
	input := domain.Input{Text: fmt.Sprintf("%s\n\n定时任务计划时间：%s (%s)", plan.Instructions, timing, plan.Timezone)}
	run := domain.Run{
		ID: newID("run"), Tenant: plan.Tenant, ConversationID: conv.ID, App: conv.App, AgentID: plan.AgentID,
		Kind: "scheduled", Input: input, Status: "queued", Version: 1, CreatedAt: now,
		Schedule: &domain.ScheduledRun{ScheduleID: plan.ID, FiringID: firing.ID, ScheduledAt: firing.ScheduledAt,
			Timezone: plan.Timezone, Delivery: plan.Delivery, Personal: plan.Personal, AdminCreated: plan.AdminCreated},
	}
	if err := enqueueRun(ctx, tx, &conv, &run, now); err != nil {
		return domain.Run{}, err
	}
	return run, nil
}

const scheduledDeliveryPrefix = "scheduled_"

const firingFields = `SELECT f.id,f.schedule_id,f.scheduled_at,f.trigger_type,f.status,f.reason,COALESCE(f.run_id,''),
	COALESCE(r.status,''),COALESCE(d.id,''),COALESCE(d.state,'')
	FROM schedule_firings f LEFT JOIN runs r ON r.tenant_id=f.tenant_id AND r.id=f.run_id
	LEFT JOIN deliveries d ON d.id=CONCAT('` + scheduledDeliveryPrefix + `', f.run_id) AND d.tenant_id=f.tenant_id`

func scanFiring(row scanner) (domain.ScheduleFiring, error) {
	var f domain.ScheduleFiring
	err := row.Scan(&f.ID, &f.ScheduleID, &f.ScheduledAt, &f.Trigger, &f.Status, &f.Reason, &f.RunID,
		&f.RunStatus, &f.DeliveryID, &f.DeliveryState)
	return f, mapMissing(err)
}

func firingByKey(ctx context.Context, q queryer, tenant, id, trigger string, key []byte) (domain.ScheduleFiring, error) {
	return scanFiring(q.QueryRowContext(ctx, firingFields+" WHERE f.tenant_id=? AND f.schedule_id=? AND f.trigger_type=? AND f.trigger_key=?",
		tenant, id, trigger, key))
}

func (s *Store) ScheduleFirings(ctx context.Context, tenant, id string, limit int) ([]domain.ScheduleFiring, error) {
	rows, err := s.db.QueryContext(ctx, firingFields+" WHERE f.tenant_id=? AND f.schedule_id=? ORDER BY f.scheduled_at DESC,f.id DESC LIMIT ?",
		tenant, id, pageSize(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.ScheduleFiring, 0)
	for rows.Next() {
		firing, err := scanFiring(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, firing)
	}
	return result, rows.Err()
}
