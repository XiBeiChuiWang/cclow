package runtime

import (
	"context"
	"errors"
	"fmt"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type personalScheduleStore interface {
	CheckPersonalSchedule(context.Context, string, string, domain.PersonalScheduleIdentity) error
	TrackPersonalScheduleCLI(context.Context, string, string, string, string) error
	BlockPersonalSchedule(context.Context, string, string, string, string) error
}

func (w *Worker) validateRunIdentity(ctx context.Context, run domain.Run) error {
	if run.Schedule != nil && run.Schedule.Personal != nil {
		store, ok := w.Store.(personalScheduleStore)
		if !ok {
			return domain.ErrUnauthorized
		}
		return store.CheckPersonalSchedule(ctx, run.Tenant, run.Schedule.ScheduleID, *run.Schedule.Personal)
	}
	return w.Users.RequireEnabled(ctx, run.Tenant, run.ProjectUserID)
}

func isScheduledPersonalCLI(r domain.Run, tool domain.ToolDefinition) bool {
	return r.Schedule != nil && r.Schedule.Personal != nil && tool.Kind == "cli" && tool.Mode == "personal"
}

func cliPrincipal(r domain.Run, d domain.ToolDefinition) domain.Principal {
	if isScheduledPersonalCLI(r, d) {
		p := r.Schedule.Personal
		return domain.Principal{Tenant: r.Tenant, App: "feishu:" + p.BindingID, User: p.OpenID,
			ProjectUserID: p.UserID, UserIssuer: p.AppID}
	}
	return domain.Principal{Tenant: r.Tenant, App: r.App, User: r.User, ProjectUserID: r.ProjectUserID, UserIssuer: r.UserIssuer}
}

func (w *Worker) finishIdentityError(ctx context.Context, lease domain.Lease, r *domain.Run, err error) error {
	switch {
	case errors.Is(err, domain.ErrUserDisabled):
		return w.fail(ctx, lease, r, "PROJECT_USER_DISABLED", "项目用户已停用")
	case errors.Is(err, application.ErrCLIAuthRequired):
		return w.fail(ctx, lease, r, "PERSONAL_SCHEDULE_AUTH_REQUIRED", "个人授权需要重新确认，定时计划已暂停。")
	case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, domain.ErrNotFound):
		return w.fail(ctx, lease, r, "PERSONAL_SCHEDULE_IDENTITY_UNAVAILABLE", "定时计划的个人执行身份已不可用")
	default:
		return err
	}
}

func (w *Worker) trackPersonalScheduleCLI(ctx context.Context, run domain.Run, d domain.ToolDefinition) error {
	store, ok := w.Store.(personalScheduleStore)
	if !ok {
		return domain.ErrUnauthorized
	}
	provider := d.Scope + ":" + d.ResourceID
	if accounts, ok := w.Accounts.(interface {
		PersonalAccountProvider(domain.ToolDefinition) (string, error)
	}); ok {
		var err error
		provider, err = accounts.PersonalAccountProvider(d)
		if err != nil {
			return err
		}
	}
	return store.TrackPersonalScheduleCLI(ctx, run.Tenant, run.Schedule.ScheduleID, run.Schedule.Personal.UserID, provider)
}

func (w *Worker) pauseForPersonalAuthorization(ctx context.Context, lease domain.Lease, run *domain.Run, tool domain.ToolDefinition) error {
	store, ok := w.Store.(personalScheduleStore)
	if !ok {
		return domain.ErrUnauthorized
	}
	id := run.Schedule.ScheduleID
	if err := store.BlockPersonalSchedule(ctx, run.Tenant, id, run.Schedule.Personal.UserID, "authorization_required"); err != nil {
		return err
	}
	text := fmt.Sprintf("定时计划 `%s` 已暂停，%s 需要重新授权。请在原私聊发一条需要使用该 CLI 的请求，完成授权后再说「恢复计划 %s」。", id, tool.ResourceID, id)
	return w.fail(ctx, lease, run, "PERSONAL_SCHEDULE_AUTH_REQUIRED", text)
}
