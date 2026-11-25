package agent

import (
	"context"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func executionUnknown() error {
	return &core.Error{Code: "EXECUTION_UNKNOWN", Message: "external operation outcome cannot be confirmed; conversation paused", HTTPStatus: 409, Stage: "tools"}
}
func (r *Runtime) settleTools(ctx context.Context, claim core.ClaimedRun, stop, lost func() bool) error {
	pending, err := r.store.PendingTools(r.ctx, claim.Lease)
	if err != nil {
		return err
	}
	for _, v := range pending {
		if r.ctx.Err() != nil || lost() {
			return context.Canceled
		}
		var result core.ToolResult
		if stop() {
			if !v.StartAuthorized {
				result = core.ToolResult{Canceled: true, ExitCode: 130}
			} else {
				if r.options.Tools == nil {
					return executionUnknown()
				}
				cancelCtx, cancel := context.WithTimeout(r.ctx, 10*time.Second)
				result, err = r.options.Tools.Cancel(cancelCtx, v, claim.Config)
				cancel()
				if err != nil {
					return executionUnknown()
				}
			}
		} else {
			if r.options.Tools == nil {
				return executionUnknown()
			}
			if !v.StartAuthorized {
				if err = r.options.Tools.Prepare(ctx, v, claim.Config); err != nil {
					if r.ctx.Err() != nil || lost() {
						return err
					}
					if stop() {
						result = core.ToolResult{Canceled: true, ExitCode: 130}
						if err = r.store.CommitToolResult(r.ctx, claim.Lease, v.ID, result); err != nil {
							return err
						}
						continue
					}
					result = core.ToolResult{ExitCode: 1, Error: core.AsError(err), Stderr: core.AsError(err).Message}
					if err = r.store.CommitToolResult(r.ctx, claim.Lease, v.ID, result); err != nil {
						return err
					}
					continue
				}
				if err = r.store.AuthorizeToolStart(r.ctx, claim.Lease, v.ID); err != nil {
					if core.AsError(err).Code == "RUN_CANCELING" {
						result = core.ToolResult{Canceled: true, ExitCode: 130}
						if err = r.store.CommitToolResult(r.ctx, claim.Lease, v.ID, result); err != nil {
							return err
						}
						continue
					}
					return err
				}
				// Only this owner has first-start authority. Recovered copies have StartAuthorized=true.
			}
			result, err = r.options.Tools.Execute(ctx, v, claim.Config)
			if r.ctx.Err() != nil || lost() {
				return context.Canceled
			}
			if err != nil {
				if stop() {
					v.StartAuthorized = true
					cancelCtx, cancel := context.WithTimeout(r.ctx, 10*time.Second)
					result, err = r.options.Tools.Cancel(cancelCtx, v, claim.Config)
					cancel()
					if err != nil {
						return executionUnknown()
					}
				} else {
					return executionUnknown()
				}
			}
		}
		if err = r.store.CommitToolResult(r.ctx, claim.Lease, v.ID, result); err != nil {
			return err
		}
	}
	return nil
}
