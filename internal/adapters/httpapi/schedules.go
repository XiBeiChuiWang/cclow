package httpapi

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func (a *API) scheduleRepository() (application.ScheduleRepository, error) {
	if a.Schedules == nil || a.Schedules.Repository == nil {
		return nil, errors.New("schedule service unavailable")
	}
	return a.Schedules.Repository, nil
}

func (a *API) listSchedules(ctx context.Context, c *app.RequestContext) error {
	tenant := c.Query("tenant_id")
	if !resourceID.MatchString(tenant) {
		return domain.ErrInvalid
	}
	repo, err := a.scheduleRepository()
	if err != nil {
		return err
	}
	items, err := repo.ListSchedules(ctx, tenant)
	if err != nil {
		return err
	}
	c.JSON(200, map[string]any{"items": items})
	return nil
}

func (a *API) saveSchedule(ctx context.Context, c *app.RequestContext) error {
	var input domain.Schedule
	if !decode(c, &input) {
		return nil
	}
	if _, err := a.scheduleRepository(); err != nil {
		return err
	}
	saved, err := a.Schedules.Save(ctx, input, a.auth.user)
	if err != nil {
		return err
	}
	_ = a.Store.Audit(ctx, a.auth.user, saved.Tenant, "schedule.save", saved.ID)
	status := 200
	if input.ID == "" {
		status = 201
	}
	c.JSON(status, saved)
	return nil
}

func (a *API) deleteSchedule(ctx context.Context, c *app.RequestContext) error {
	tenant, id := c.Query("tenant_id"), c.Param("id")
	var request struct {
		Version int64 `json:"version"`
	}
	if !decode(c, &request) {
		return nil
	}
	if !resourceID.MatchString(tenant) || !resourceID.MatchString(id) || request.Version < 1 {
		return domain.ErrInvalid
	}
	repo, err := a.scheduleRepository()
	if err != nil {
		return err
	}
	if err := repo.DeleteSchedule(ctx, tenant, id, request.Version); err != nil {
		return err
	}
	_ = a.Store.Audit(ctx, a.auth.user, tenant, "schedule:"+id, "deleted")
	c.SetStatusCode(204)
	return nil
}

func (a *API) previewSchedule(_ context.Context, c *app.RequestContext) error {
	var input struct {
		Cron     string `json:"cron"`
		Timezone string `json:"timezone"`
	}
	if !decode(c, &input) {
		return nil
	}
	zone := strings.TrimSpace(input.Timezone)
	if zone == "" {
		zone = "Asia/Shanghai"
	}
	times, err := application.PreviewSchedule(input.Cron, zone, time.Now(), 3)
	if err != nil {
		return err
	}
	c.JSON(200, map[string]any{"times": times})
	return nil
}

func (a *API) scheduleFirings(ctx context.Context, c *app.RequestContext) error {
	tenant, id := c.Query("tenant_id"), c.Param("id")
	if !resourceID.MatchString(tenant) || !resourceID.MatchString(id) {
		return domain.ErrInvalid
	}
	repo, err := a.scheduleRepository()
	if err != nil {
		return err
	}
	items, err := repo.ScheduleFirings(ctx, tenant, id, 50)
	if err != nil {
		return err
	}
	c.JSON(200, map[string]any{"items": items})
	return nil
}

func (a *API) trialSchedule(ctx context.Context, c *app.RequestContext) error {
	tenant, id := c.Query("tenant_id"), c.Param("id")
	if !resourceID.MatchString(tenant) || !resourceID.MatchString(id) {
		return domain.ErrInvalid
	}
	key, err := checkKey(c)
	if err != nil {
		return err
	}
	repo, err := a.scheduleRepository()
	if err != nil {
		return err
	}
	firing, err := repo.TrialSchedule(ctx, tenant, id, key)
	if err != nil {
		return err
	}
	c.JSON(202, firing)
	return nil
}
