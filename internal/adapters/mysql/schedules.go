package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

var _ application.ScheduleRepository = (*Store)(nil)

const scheduleFields = `tenant_id,id,agent_id,name,instructions,cron,timezone,enabled,version,next_fire_at,created_by,delivery,
	COALESCE(creator_user_id,''),personal,pause_reason,source_key IS NULL`

const activeSchedule = `retired_at IS NULL AND (source_key IS NULL OR creator_user_id IS NOT NULL)`

func scanSchedule(row scanner) (domain.Schedule, error) {
	var s domain.Schedule
	var next sql.NullTime
	var target, personal []byte
	err := row.Scan(&s.Tenant, &s.ID, &s.AgentID, &s.Name, &s.Instructions, &s.Cron, &s.Timezone,
		&s.Enabled, &s.Version, &next, &s.CreatedBy, &target, &s.CreatorUserID, &personal, &s.PauseReason, &s.AdminCreated)
	if err != nil {
		return domain.Schedule{}, mapMissing(err)
	}
	if next.Valid {
		s.NextFireAt = &next.Time
	}
	if len(target) != 0 {
		if err = json.Unmarshal(target, &s.Delivery); err != nil {
			return domain.Schedule{}, err
		}
	}
	if len(personal) != 0 {
		if err = json.Unmarshal(personal, &s.Personal); err != nil {
			return domain.Schedule{}, err
		}
	}
	s.PersonalExecution = s.Personal != nil
	return s, nil
}

func lockSchedule(ctx context.Context, tx *sql.Tx, tenant, id string) (domain.Schedule, error) {
	return scanSchedule(tx.QueryRowContext(ctx, "SELECT "+scheduleFields+" FROM schedules WHERE tenant_id=? AND id=? AND "+activeSchedule+" FOR UPDATE", tenant, id))
}

func requestKeyDigest(key string) []byte {
	if key == "" {
		return nil
	}
	digest := sha256.Sum256([]byte(key))
	return digest[:]
}

func (s *Store) SaveSchedule(ctx context.Context, draft domain.Schedule, source string) (domain.Schedule, error) {
	if draft.Tenant == "" || draft.AgentID == "" || source != "" && (draft.ID != "" || draft.CreatorUserID == "") {
		return domain.Schedule{}, domain.ErrInvalid
	}
	digest := requestKeyDigest(source)
	draft.AdminCreated = source == ""
	if draft.Delivery != nil {
		target := *draft.Delivery
		draft.Delivery = &target
	}
	saved, err := scheduleTransaction(ctx, s.db, func(tx *sql.Tx) (domain.Schedule, error) {
		var old domain.Schedule
		if draft.ID != "" {
			var err error
			old, err = lockSchedule(ctx, tx, draft.Tenant, draft.ID)
			if err != nil {
				return domain.Schedule{}, err
			}
			if old.Version != draft.Version {
				return domain.Schedule{}, domain.ErrConflict
			}
			draft.CreatedBy, draft.AdminCreated = old.CreatedBy, old.AdminCreated
			draft.Personal, draft.CreatorUserID, draft.PauseReason = old.Personal, old.CreatorUserID, old.PauseReason
			if old.Personal != nil && (draft.Enabled || draft.AgentID != old.AgentID || draft.Name != old.Name ||
				draft.Instructions != old.Instructions || draft.Cron != old.Cron || draft.Timezone != old.Timezone ||
				!samePersonalDestination(draft.Delivery, old.Delivery)) {
				return domain.Schedule{}, fmt.Errorf("%w: 请由创建人在原私聊中管理个人定时计划", domain.ErrConflict)
			}
		}
		if err := enabledScheduleProject(ctx, tx, draft.Tenant); err != nil {
			return domain.Schedule{}, err
		}
		if source != "" {
			replay, err := findScheduleBySource(ctx, tx, draft.Tenant, digest)
			if err == nil || !errors.Is(err, domain.ErrNotFound) {
				return replay, err
			}
		}
		if draft.CreatorUserID != "" && old.ID == "" {
			if err := activeProjectUser(ctx, tx, draft.Tenant, draft.CreatorUserID); err != nil {
				return domain.Schedule{}, err
			}
		}
		if draft.Personal != nil && old.ID == "" {
			if err := personalIdentityEnabled(ctx, tx, draft.Tenant, *draft.Personal); err != nil {
				return domain.Schedule{}, err
			}
		}
		target, err := prepareScheduleTarget(ctx, tx, draft, old, source != "")
		if err != nil {
			return domain.Schedule{}, err
		}
		now, err := dbTime(ctx, tx)
		if err != nil {
			return domain.Schedule{}, err
		}
		next, err := application.NextScheduleFire(draft.Cron, draft.Timezone, now)
		if err != nil {
			return domain.Schedule{}, err
		}
		draft.NextFireAt = nil
		if draft.Enabled {
			draft.NextFireAt = &next
			if old.Enabled && old.Cron == draft.Cron && old.Timezone == draft.Timezone && old.NextFireAt != nil {
				draft.NextFireAt = old.NextFireAt
			}
		}
		draft.Version++
		draft.PersonalExecution = draft.Personal != nil
		if draft.ID == "" {
			draft.ID = newID("sched")
			var personal []byte
			if draft.Personal != nil {
				personal, err = json.Marshal(draft.Personal)
				if err != nil {
					return domain.Schedule{}, err
				}
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO schedules
				(tenant_id,id,agent_id,name,instructions,cron,timezone,enabled,version,next_fire_at,created_by,delivery,
				creator_user_id,personal,pause_reason,source_key,created_at,updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,NULLIF(?,''),?,?,?,?,?)`, draft.Tenant, draft.ID, draft.AgentID, draft.Name,
				draft.Instructions, draft.Cron, draft.Timezone, draft.Enabled, draft.Version, draft.NextFireAt,
				draft.CreatedBy, target, draft.CreatorUserID, personal, draft.PauseReason, digest, now, now)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE schedules SET agent_id=?,name=?,instructions=?,cron=?,timezone=?,enabled=?,
				version=?,next_fire_at=?,delivery=?,updated_at=? WHERE tenant_id=? AND id=?`,
				draft.AgentID, draft.Name, draft.Instructions, draft.Cron, draft.Timezone, draft.Enabled, draft.Version,
				draft.NextFireAt, target, now, draft.Tenant, draft.ID)
		}
		return draft, err
	})
	if duplicate(err) && source != "" {
		return s.FindChatCreation(ctx, draft.Tenant, source)
	}
	return saved, err
}

func samePersonalDestination(a, b *domain.DeliveryTarget) bool {
	return a != nil && b != nil && a.BindingID == b.BindingID && a.RecipientType == b.RecipientType &&
		a.RecipientID == b.RecipientID && a.NotifyOnFailure == b.NotifyOnFailure
}

func enabledScheduleProject(ctx context.Context, tx *sql.Tx, tenant string) error {
	if err := ensureProjectNotRetired(ctx, tx, tenant, true); err != nil {
		return err
	}
	project, err := currentResource(ctx, tx, "", "tenant", tenant)
	if err == nil && !project.Enabled {
		return domain.ErrNotFound
	}
	return err
}

func prepareScheduleTarget(ctx context.Context, tx *sql.Tx, draft, old domain.Schedule, fromChat bool) ([]byte, error) {
	if draft.Enabled || draft.AgentID != old.AgentID {
		if _, err := enabledAgent(ctx, tx, draft.Tenant, draft.AgentID); err != nil {
			return nil, err
		}
	}
	target := draft.Delivery
	if target == nil {
		return nil, nil
	}
	// An administrator can turn off a plan after its destination is retired.
	if !draft.Enabled && old.Delivery != nil && target.BindingID == old.Delivery.BindingID &&
		target.RecipientType == old.Delivery.RecipientType && target.RecipientID == old.Delivery.RecipientID {
		target.AppID = old.Delivery.AppID
		return json.Marshal(target)
	}
	identity, err := scheduleFeishuBinding(ctx, tx, draft.Tenant, target.BindingID)
	if err != nil {
		return nil, err
	}
	if fromChat && (identity.AppID != target.AppID || identity.AgentID != draft.AgentID) {
		return nil, domain.ErrConflict
	}
	target.AppID = identity.AppID
	return json.Marshal(target)
}

type scheduleBot struct {
	AppID   string `json:"app_id"`
	AgentID string `json:"agent_id"`
}

func bindingAppMatches(binding domain.Resource, appID string) bool {
	var identity scheduleBot
	return appID != "" && binding.Enabled && json.Unmarshal(binding.Data, &identity) == nil && identity.AppID == appID
}

func scheduleFeishuBinding(ctx context.Context, tx *sql.Tx, tenant, bindingID string) (scheduleBot, error) {
	binding, err := scanResource(tx.QueryRowContext(ctx, currentResourceFields+`
		WHERE rsrc.tenant_id=? AND rsrc.kind='feishu' AND rsrc.id=? AND rsrc.retired_at IS NULL FOR SHARE`,
		tenant, bindingID))
	if err != nil {
		return scheduleBot{}, err
	}
	var identity scheduleBot
	if !binding.Enabled || json.Unmarshal(binding.Data, &identity) != nil || identity.AppID == "" {
		return scheduleBot{}, fmt.Errorf("%w: 飞书机器人不可用", domain.ErrInvalid)
	}
	return identity, nil
}

func findScheduleBySource(ctx context.Context, q queryer, tenant string, digest []byte) (domain.Schedule, error) {
	return scanSchedule(q.QueryRowContext(ctx, "SELECT "+scheduleFields+" FROM schedules WHERE tenant_id=? AND source_key=? AND "+activeSchedule, tenant, digest))
}

func (s *Store) FindChatCreation(ctx context.Context, tenant, requestKey string) (domain.Schedule, error) {
	return findScheduleBySource(ctx, s.db, tenant, requestKeyDigest(requestKey))
}

func (s *Store) PauseFromChat(ctx context.Context, tenant, owner, idOrName string) (domain.Schedule, error) {
	return s.setScheduleFromChat(ctx, tenant, owner, idOrName, false)
}

func (s *Store) ResumeFromChat(ctx context.Context, tenant, owner, idOrName string) (domain.Schedule, error) {
	return s.setScheduleFromChat(ctx, tenant, owner, idOrName, true)
}

func (s *Store) setScheduleFromChat(ctx context.Context, tenant, owner, idOrName string, enabled bool) (domain.Schedule, error) {
	return scheduleTransaction(ctx, s.db, func(tx *sql.Tx) (domain.Schedule, error) {
		schedule, err := lockSchedule(ctx, tx, tenant, idOrName)
		if errors.Is(err, domain.ErrNotFound) {
			rows, err := tx.QueryContext(ctx, "SELECT "+scheduleFields+
				" FROM schedules WHERE tenant_id=? AND created_by=? AND name=? AND "+activeSchedule+" LIMIT 2 FOR UPDATE", tenant, owner, idOrName)
			if err != nil {
				return domain.Schedule{}, err
			}
			defer rows.Close()
			schedule, err = readNamedSchedule(rows)
			if err != nil {
				return domain.Schedule{}, err
			}
		} else if err != nil {
			return domain.Schedule{}, err
		}
		if schedule.CreatedBy != owner {
			return domain.Schedule{}, domain.ErrNotFound
		}
		if schedule.Enabled == enabled {
			return schedule, nil
		}
		var next *time.Time
		if enabled {
			if err := enabledScheduleProject(ctx, tx, tenant); err != nil {
				return domain.Schedule{}, err
			}
			if schedule.Personal != nil {
				if err := personalIdentityEnabled(ctx, tx, tenant, *schedule.Personal); err != nil {
					return domain.Schedule{}, err
				}
			}
			now, err := dbTime(ctx, tx)
			if err != nil {
				return domain.Schedule{}, err
			}
			fire, err := application.NextScheduleFire(schedule.Cron, schedule.Timezone, now)
			if err != nil {
				return domain.Schedule{}, err
			}
			next = &fire
			schedule.PauseReason = ""
		}
		schedule.Enabled, schedule.NextFireAt = enabled, next
		schedule.Version++
		_, err = tx.ExecContext(ctx, `UPDATE schedules SET enabled=?,next_fire_at=?,pause_reason=?,version=?,updated_at=UTC_TIMESTAMP(6)
			WHERE tenant_id=? AND id=?`, enabled, next, schedule.PauseReason, schedule.Version, tenant, schedule.ID)
		return schedule, err
	})
}

func readNamedSchedule(rows *sql.Rows) (domain.Schedule, error) {
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return domain.Schedule{}, err
		}
		return domain.Schedule{}, domain.ErrNotFound
	}
	schedule, err := scanSchedule(rows)
	if err != nil {
		return domain.Schedule{}, err
	}
	if rows.Next() {
		return domain.Schedule{}, fmt.Errorf("%w: 存在同名计划，请提供计划 ID", domain.ErrConflict)
	}
	return schedule, rows.Err()
}

func (s *Store) ListSchedules(ctx context.Context, tenant string) ([]domain.Schedule, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+scheduleFields+" FROM schedules WHERE tenant_id=? AND "+activeSchedule+" ORDER BY created_at DESC,id DESC", tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Schedule, 0)
	for rows.Next() {
		schedule, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, schedule)
	}
	return result, rows.Err()
}

func (s *Store) DeleteSchedule(ctx context.Context, tenant, id string, version int64) error {
	_, err := scheduleTransaction(ctx, s.db, func(tx *sql.Tx) (struct{}, error) {
		plan, err := lockSchedule(ctx, tx, tenant, id)
		if err != nil {
			return struct{}{}, err
		}
		if plan.Version != version {
			return struct{}{}, domain.ErrConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE schedules SET retired_at=UTC_TIMESTAMP(6),updated_at=UTC_TIMESTAMP(6),
			enabled=FALSE,next_fire_at=NULL,version=version+1 WHERE tenant_id=? AND id=?`, tenant, id)
		return struct{}{}, err
	})
	return err
}
