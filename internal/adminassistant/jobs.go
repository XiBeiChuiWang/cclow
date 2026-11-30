package adminassistant

import (
	"context"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (a *Assistant) awaitJob(ctx context.Context, state *actionContext, job core.ManagementJob) (core.ManagementJob, error) {
	state.activity.JobID = job.ID
	state.activity.Message = "后台任务已提交，等待执行结果…"
	state.emit("assistant.activity", *state.activity)
	poll := time.NewTicker(500 * time.Millisecond)
	defer poll.Stop()
	for {
		switch job.Status {
		case "succeeded":
			return job, nil
		case "failed", "canceled", "needs_attention":
			if job.Error != nil {
				return job, job.Error
			}
			return job, core.Conflict("ASSISTANT_JOB_INCOMPLETE", "后台任务已结束，请查看任务记录")
		}
		select {
		case <-ctx.Done():
			return job, ctx.Err()
		case <-poll.C:
			current, err := a.manager.Store.GetManagementJob(ctx, job.TenantID, job.ID)
			if err != nil {
				return job, err
			}
			if current.Status != job.Status && current.Status == "running" {
				state.activity.Message = "后台任务正在执行…"
				state.emit("assistant.activity", *state.activity)
			}
			job = current
		}
	}
}
