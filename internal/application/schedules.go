package application

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/robfig/cron/v3"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type ScheduleRepository interface {
	SaveSchedule(context.Context, domain.Schedule, string) (domain.Schedule, error)
	FindChatCreation(context.Context, string, string) (domain.Schedule, error)
	PauseFromChat(context.Context, string, string, string) (domain.Schedule, error)
	ResumeFromChat(context.Context, string, string, string) (domain.Schedule, error)
	ListSchedules(context.Context, string) ([]domain.Schedule, error)
	DeleteSchedule(context.Context, string, string, int64) error
	ScheduleFirings(context.Context, string, string, int) ([]domain.ScheduleFiring, error)
	TrialSchedule(context.Context, string, string, string) (domain.ScheduleFiring, error)
}

type ScheduleChatService interface {
	CreateFromChat(context.Context, domain.Schedule, string) (domain.Schedule, error)
	PauseFromChat(context.Context, string, string, string) (domain.Schedule, error)
	FindChatCreation(context.Context, string, string) (domain.Schedule, error)
}

type ScheduleDispatcher interface {
	DatabaseTime(context.Context) (time.Time, error)
	DispatchSchedule(context.Context, time.Time) (bool, error)
}

type ScheduleLeader interface {
	WithScheduleLeadership(context.Context, func(ScheduleDispatcher) error) error
}

type ScheduleService struct {
	Repository ScheduleRepository
}

var (
	scheduleResourceID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)
	recipientID        = regexp.MustCompile(`^(oc|ou)_[a-zA-Z0-9_-]{1,190}$`)
)

func (s ScheduleService) Save(ctx context.Context, draft domain.Schedule, administrator string) (domain.Schedule, error) {
	draft.CreatedBy = administrator
	draft.Personal, draft.CreatorUserID, draft.PersonalExecution, draft.PauseReason = nil, "", false, ""
	return s.save(ctx, draft, "")
}

func (s ScheduleService) CreateFromChat(ctx context.Context, draft domain.Schedule, requestKey string) (domain.Schedule, error) {
	if draft.ID != "" || draft.Version != 0 || draft.Delivery == nil || draft.Delivery.AppID == "" ||
		draft.CreatorUserID == "" || !strings.HasPrefix(draft.CreatedBy, "feishu:") || requestKey == "" || len(requestKey) > 256 {
		return domain.Schedule{}, domain.ErrInvalid
	}
	draft.Enabled = true
	if p := draft.Personal; p != nil {
		d := draft.Delivery
		if p.UserID == "" || p.UserID != draft.CreatorUserID || d.RecipientType != "open_id" ||
			p.OpenID != d.RecipientID || p.BindingID != d.BindingID || p.AppID != d.AppID {
			return domain.Schedule{}, domain.ErrInvalid
		}
	}
	return s.save(ctx, draft, requestKey)
}

func (s ScheduleService) save(ctx context.Context, draft domain.Schedule, requestKey string) (domain.Schedule, error) {
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Instructions = strings.TrimSpace(draft.Instructions)
	draft.Cron = strings.Join(strings.Fields(draft.Cron), " ")
	draft.Timezone = strings.TrimSpace(draft.Timezone)
	if draft.Timezone == "" {
		draft.Timezone = "Asia/Shanghai"
	}
	if !scheduleResourceID.MatchString(draft.Tenant) || !scheduleResourceID.MatchString(draft.AgentID) ||
		draft.ID != "" && !scheduleResourceID.MatchString(draft.ID) || draft.Version < 0 ||
		(draft.ID == "") != (draft.Version == 0) || draft.Name == "" || len(draft.Name) > 160 ||
		draft.Instructions == "" || len(draft.Instructions) > 64<<10 || draft.CreatedBy == "" || len(draft.CreatedBy) > 192 {
		return domain.Schedule{}, fmt.Errorf("%w: 请填写有效的项目、Agent、任务名称和指令", domain.ErrInvalid)
	}
	if d := draft.Delivery; d != nil {
		matchesType := d.RecipientType == "chat_id" && strings.HasPrefix(d.RecipientID, "oc_") ||
			d.RecipientType == "open_id" && strings.HasPrefix(d.RecipientID, "ou_")
		if !scheduleResourceID.MatchString(d.BindingID) || !recipientID.MatchString(d.RecipientID) || !matchesType {
			return domain.Schedule{}, fmt.Errorf("%w: 飞书机器人及接收目标无效", domain.ErrInvalid)
		}
	}
	if _, err := PreviewSchedule(draft.Cron, draft.Timezone, time.Now(), 1); err != nil {
		return domain.Schedule{}, err
	}
	return s.Repository.SaveSchedule(ctx, draft, requestKey)
}

func (s ScheduleService) FindChatCreation(ctx context.Context, tenant, requestKey string) (domain.Schedule, error) {
	return s.Repository.FindChatCreation(ctx, tenant, requestKey)
}

func (s ScheduleService) PauseFromChat(ctx context.Context, tenant, owner, idOrName string) (domain.Schedule, error) {
	if !scheduleResourceID.MatchString(tenant) || !strings.HasPrefix(owner, "feishu:") ||
		strings.TrimSpace(idOrName) == "" || len(idOrName) > 160 {
		return domain.Schedule{}, domain.ErrInvalid
	}
	return s.Repository.PauseFromChat(ctx, tenant, owner, strings.TrimSpace(idOrName))
}

func (s ScheduleService) ResumeFromChat(ctx context.Context, tenant, owner, idOrName string) (domain.Schedule, error) {
	if !scheduleResourceID.MatchString(tenant) || !strings.HasPrefix(owner, "feishu:") ||
		strings.TrimSpace(idOrName) == "" || len(idOrName) > 160 {
		return domain.Schedule{}, domain.ErrInvalid
	}
	return s.Repository.ResumeFromChat(ctx, tenant, owner, strings.TrimSpace(idOrName))
}

func PreviewSchedule(spec, zone string, after time.Time, count int) ([]time.Time, error) {
	if len(spec) > 128 || len(strings.Fields(spec)) != 5 || strings.Contains(spec, "=") || count < 1 || count > 10 {
		return nil, fmt.Errorf("%w: Cron 需要五个字段", domain.ErrInvalid)
	}
	location, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" || len(zone) > 64 {
		return nil, fmt.Errorf("%w: 请选择有效的 IANA 时区", domain.ErrInvalid)
	}
	schedule, err := cron.ParseStandard(spec)
	if err != nil {
		return nil, fmt.Errorf("%w: Cron 表达式无效", domain.ErrInvalid)
	}
	times := make([]time.Time, 0, count)
	next := after.In(location)
	for range count {
		next = schedule.Next(next)
		if next.IsZero() {
			return nil, fmt.Errorf("%w: 此计划没有可用的执行时间", domain.ErrInvalid)
		}
		times = append(times, next.UTC())
	}
	return times, nil
}

func NextScheduleFire(spec, zone string, after time.Time) (time.Time, error) {
	times, err := PreviewSchedule(spec, zone, after, 1)
	if err != nil {
		return time.Time{}, err
	}
	return times[0], nil
}

// Run returns when cancellation releases scheduler leadership and all DB work.
func RunScheduler(ctx context.Context, leader ScheduleLeader, report func(error)) {
	for ctx.Err() == nil {
		err := leader.WithScheduleLeadership(ctx, func(dispatcher ScheduleDispatcher) error {
			cutoff, err := dispatcher.DatabaseTime(ctx)
			if err != nil {
				return err
			}
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for ctx.Err() == nil {
				for range 100 {
					found, err := dispatcher.DispatchSchedule(ctx, cutoff)
					if err != nil {
						return err
					}
					if !found {
						break
					}
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-ticker.C:
				}
			}
			return ctx.Err()
		})
		if err != nil && ctx.Err() == nil && !errors.Is(err, context.Canceled) && report != nil {
			report(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}
