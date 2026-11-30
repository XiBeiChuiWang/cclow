package agent

import (
	"context"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (r *Runtime) prepareContext(ctx context.Context, claim core.ClaimedRun, definitions []core.ToolDefinition, force bool, focus string) (core.ModelRequest, *core.Compaction, error) {
	var empty core.ModelRequest
	for {
		if e := ctx.Err(); e != nil {
			return empty, nil, e
		}
		current, e := r.store.GetRun(r.ctx, claim.Run.TenantID, claim.Run.ID)
		if e != nil {
			return empty, nil, e
		}
		state, e := r.store.ContextState(r.ctx, claim.Lease)
		if e != nil {
			return empty, nil, e
		}
		state.Focus = focus
		plan, e := r.contextBuilder.Plan(claim.Config, state, definitions, force || current.ForceContextCompaction)
		if e != nil {
			return empty, nil, e
		}
		if !plan.NeedsCompaction {
			if current.ForceContextCompaction {
				return empty, nil, core.Conflict("MODEL_CONTEXT_OVERFLOW", "context cannot be reduced while retaining a valid current input")
			}
			return plan.Request, state.Compaction, nil
		}
		policy, e := claim.Config.Context.Normalize(claim.Config.Model)
		if e != nil {
			return empty, nil, e
		}
		if current.CompactionCount >= policy.MaxCompactions {
			return empty, nil, core.Conflict("COMPACTION_BUDGET_EXCEEDED", "run compaction budget exhausted")
		}
		committed := false
		for used := current.SummaryAttemptCount; used < policy.MaxSummaryAttempts; used++ {
			attempt, e := r.store.StartAttempt(r.ctx, claim.Lease, plan.SummaryRequest)
			if e != nil {
				return empty, nil, e
			}
			response, e := r.provider.Generate(core.WithCallScope(ctx, core.CallScope{RunID: claim.Run.ID, AttemptID: attempt.ID}), plan.SummaryRequest, func(core.Delta) {})
			if ctx.Err() != nil {
				return empty, nil, ctx.Err()
			}
			if e == nil && (response.FinishReason != "stop" || len(response.ToolCalls) > 0 || strings.TrimSpace(response.Text) == "" || r.contextBuilder.Count(response.Text) > policy.SummaryTokens) {
				e = &core.Error{Code: "INVALID_SUMMARY", Message: "summary is incomplete or exceeds its budget", HTTPStatus: 502}
			}
			if e != nil {
				problem := core.AsError(e)
				if err := r.store.FailAttempt(r.ctx, claim.Lease, attempt.ID, problem); err != nil {
					return empty, nil, err
				}
				if !problem.Retryable || used+1 >= policy.MaxSummaryAttempts {
					return empty, nil, problem
				}
				continue
			}
			summary := core.Compaction{ID: core.NewID("compaction"), Summary: response.Text, CoveredUntilSeq: plan.CoveredUntilSeq, FirstKeptSeq: plan.FirstKeptSeq, BaseCompactionID: plan.BaseCompactionID, ModelAttemptID: attempt.ID, StrategyVersion: "bounded-groups-v1", EstimatedSummaryTokens: r.contextBuilder.Count(response.Text), EstimatedInputTokens: plan.EstimatedSummaryInputTokens}
			if e = r.store.CommitCompaction(r.ctx, claim.Lease, summary, response, plan.ExpectedLastMessageSeq); e != nil {
				return empty, nil, e
			}
			if claim.Run.Trigger == "compaction" {
				return plan.Request, &summary, nil
			}
			committed = true
			force = false
			break
		}
		if !committed {
			return empty, nil, core.Conflict("COMPACTION_BUDGET_EXCEEDED", "summary attempt budget exhausted")
		}
	}
}
