// Package agent advances durable runs independently of request lifetimes.
package agent

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	contextbuilder "github.com/XiBeiChuiWang/cclow/internal/context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type Options struct {
	Guard         func(context.Context, core.AgentConfig) error
	TokenCounter  contextbuilder.TokenCounter
	Tools         core.ToolExecutor
	MaxActive     int
	PollInterval  time.Duration
	LeaseDuration time.Duration
}
type Runtime struct {
	contextBuilder *contextbuilder.Builder
	store          core.Store
	provider       core.ModelProvider
	options        Options
	owner          string
	ctx            context.Context
	cancel         context.CancelFunc
	startOnce      sync.Once
	closeOnce      sync.Once
	wg             sync.WaitGroup
	stopped        chan struct{}
	wake           chan struct{}
	bus            eventBus
}

func New(store core.Store, provider core.ModelProvider, options Options) *Runtime {
	if options.MaxActive <= 0 {
		options.MaxActive = 20
	}
	if options.PollInterval <= 0 {
		options.PollInterval = 200 * time.Millisecond
	}
	if options.LeaseDuration <= 0 {
		options.LeaseDuration = 10 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Runtime{contextBuilder: contextbuilder.New(options.TokenCounter), store: store, provider: provider, options: options, owner: core.NewID("instance"), ctx: ctx, cancel: cancel, stopped: make(chan struct{}), wake: make(chan struct{}, 1)}
}
func (r *Runtime) Start(parent context.Context) {
	r.startOnce.Do(func() {
		if r.ctx.Err() != nil {
			return
		}
		stop := context.AfterFunc(parent, r.cancel)
		r.wg.Add(1)
		go func() { defer r.wg.Done(); defer stop(); r.dispatch() }()
	})
}
func (r *Runtime) Close(ctx context.Context) error {
	r.closeOnce.Do(func() { r.cancel(); go func() { r.wg.Wait(); r.bus.close(); close(r.stopped) }() })
	select {
	case <-r.stopped:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (r *Runtime) Subscribe(tenantID, conversationID string) (<-chan core.Delta, func()) {
	return r.bus.subscribe(tenantID, conversationID)
}
func (r *Runtime) Wake() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}
func (r *Runtime) dispatch() {
	ticker := time.NewTicker(r.options.PollInterval)
	defer ticker.Stop()
	capacity := make(chan struct{}, r.options.MaxActive)
	for {
		for r.ctx.Err() == nil {
			select {
			case capacity <- struct{}{}:
			default:
				goto waiting
			}
			claim, err := r.store.Claim(r.ctx, r.owner, r.options.LeaseDuration)
			if err != nil || claim == nil {
				<-capacity
				if err != nil && r.ctx.Err() == nil {
					slog.Warn("claim run failed", "code", core.AsError(err).Code)
				}
				break
			}
			r.wg.Add(1)
			go func() { defer r.wg.Done(); defer func() { <-capacity; r.Wake() }(); r.execute(*claim) }()
		}
	waiting:
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		case <-r.wake:
		}
	}
}
func (r *Runtime) execute(claim core.ClaimedRun) {
	if claim.Run.StartedAt == nil {
		return
	}
	deadline := claim.Run.StartedAt.Add(time.Duration(claim.Config.MaxRunSeconds)*time.Second + time.Duration(claim.Run.PausedMilliseconds)*time.Millisecond)
	if claim.Config.MaxRunSeconds <= 0 {
		deadline = claim.Run.StartedAt.Add(10*time.Minute + time.Duration(claim.Run.PausedMilliseconds)*time.Millisecond)
	}
	runContext := core.WithCallScope(r.ctx, core.CallScope{RunID: claim.Run.ID})
	ctx, cancel := context.WithDeadline(runContext, deadline)
	defer cancel()
	var guardFailed, userCanceled atomic.Bool
	guardDone := make(chan struct{})
	heartbeatDone := make(chan struct{})
	defer func() { close(guardDone); <-heartbeatDone }()
	interval := r.options.LeaseDuration / 3
	if interval < 10*time.Millisecond {
		interval = 10 * time.Millisecond
	}
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-guardDone:
				return
			case <-r.ctx.Done():
				return
			case <-ticker.C:
				canceled, err := r.store.Renew(r.ctx, claim.Lease, r.options.LeaseDuration)
				if err != nil {
					guardFailed.Store(true)
					cancel()
					return
				}
				if canceled {
					userCanceled.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	finish := func(status string, problem *core.Error) {
		if r.ctx.Err() != nil || guardFailed.Load() {
			return
		}
		if err := r.store.Finish(r.ctx, claim.Lease, status, problem); err != nil && r.ctx.Err() == nil {
			slog.Warn("finish run failed", "run_id", claim.Run.ID, "code", core.AsError(err).Code)
		}
	}
	for {
		if r.ctx.Err() != nil || guardFailed.Load() {
			return
		}
		canceled, err := r.store.Renew(r.ctx, claim.Lease, r.options.LeaseDuration)
		if err != nil {
			return
		}
		if canceled {
			userCanceled.Store(true)
			cancel()
		}
		if inputs, ok := r.store.(core.InputFileProvider); ok {
			refs, e := inputs.InputFilesForRun(r.ctx, claim.Lease)
			if e != nil {
				if core.AsError(e).Code == "FILE_REFERENCE_LIMIT" {
					if settleErr := r.settleTools(ctx, claim, func() bool { return true }, func() bool { return guardFailed.Load() }); settleErr != nil {
						if core.AsError(settleErr).Code == "EXECUTION_UNKNOWN" {
							finish("needs_attention", core.AsError(settleErr))
						}
						return
					}
					finish("failed", core.AsError(e))
				}
				return
			}
			claim.Config.InputFiles = refs
		}
		shouldStop := func() bool { return userCanceled.Load() || ctx.Err() != nil }
		if err = r.settleTools(ctx, claim, shouldStop, func() bool { return guardFailed.Load() }); err != nil {
			if r.ctx.Err() != nil || guardFailed.Load() {
				return
			}
			if core.AsError(err).Code == "EXECUTION_UNKNOWN" {
				finish("needs_attention", core.AsError(err))
			}
			return
		}
		if r.ctx.Err() != nil || guardFailed.Load() {
			return
		}
		if userCanceled.Load() {
			finish("canceled", nil)
			return
		}
		if ctx.Err() != nil {
			finish("failed", deadlineError())
			return
		}
		if r.options.Guard != nil {
			if err = r.options.Guard(ctx, claim.Config); err != nil {
				finish("failed", core.AsError(err))
				return
			}
		}
		if claim.Run.Trigger == "compaction" {
			_, _, err = r.prepareContext(ctx, claim, nil, true, claim.Run.Input.Text())
			if r.ctx.Err() != nil || guardFailed.Load() {
				return
			}
			if err != nil {
				if userCanceled.Load() || core.AsError(err).Code == "RUN_CANCELING" {
					finish("canceled", nil)
				} else if ctx.Err() != nil {
					finish("failed", deadlineError())
				} else {
					finish("failed", core.AsError(err))
				}
				return
			}
			current, err := r.store.GetRun(r.ctx, claim.Run.TenantID, claim.Run.ID)
			if err != nil {
				return
			}
			if current.Terminal() {
				return
			}
			_ = r.store.CompleteMaintenance(r.ctx, claim.Lease)
			return
		}
		_, err = r.store.Admit(r.ctx, claim.Lease)
		if err != nil {
			if core.AsError(err).Code == "RUN_CANCELING" {
				continue
			}
			if core.AsError(err).Code == "HISTORY_LIMIT_EXCEEDED" {
				finish("failed", core.AsError(err))
			}
			return
		}
		current, err := r.store.GetRun(r.ctx, claim.Run.TenantID, claim.Run.ID)
		if err != nil {
			return
		}
		maxSteps := claim.Config.MaxSteps
		if maxSteps <= 0 {
			maxSteps = 24
		}
		if current.ModelStepCount >= maxSteps {
			finish("failed", core.Conflict("STEP_BUDGET_EXCEEDED", "model step budget exhausted"))
			return
		}
		var definitions []core.ToolDefinition
		if r.options.Tools != nil {
			definitions, err = core.ResolveTools(ctx, r.options.Tools, claim.Config, claim.Run.ConversationID)
			if err != nil {
				if r.ctx.Err() == nil && !guardFailed.Load() {
					if userCanceled.Load() {
						continue
					}
					finish("failed", core.AsError(err))
				}
				return
			}
		}
		request, _, err := r.prepareContext(ctx, claim, definitions, false, "")
		if err != nil {
			if r.ctx.Err() != nil || guardFailed.Load() {
				return
			}
			if userCanceled.Load() || core.AsError(err).Code == "RUN_CANCELING" {
				continue
			}
			if ctx.Err() != nil {
				finish("failed", deadlineError())
			} else {
				finish("failed", core.AsError(err))
			}
			return
		}
		maxAttempts := claim.Config.MaxAttempts
		if maxAttempts <= 0 {
			maxAttempts = 3
		}
		advance := false
		for used := current.StepAttemptCount; used < maxAttempts; used++ {
			if r.ctx.Err() != nil || guardFailed.Load() {
				return
			}
			if shouldStop() {
				break
			}
			request.Debug = claim.Run.Trigger == "debug"
			attempt, err := r.store.StartAttempt(r.ctx, claim.Lease, request)
			if err != nil {
				code := core.AsError(err).Code
				if code == "RUN_CANCELING" {
					break
				}
				if code == "ATTEMPT_BUDGET_EXCEEDED" || code == "STEP_BUDGET_EXCEEDED" {
					finish("failed", core.AsError(err))
				}
				return
			}
			response, err := r.provider.Generate(core.WithCallScope(ctx, core.CallScope{RunID: claim.Run.ID, AttemptID: attempt.ID}), request, func(delta core.Delta) {
				if delta.Type == "reasoning_summary.delta" && !request.Debug {
					return
				}
				delta.TenantID = claim.Run.TenantID
				delta.ConversationID = claim.Run.ConversationID
				delta.RunID = claim.Run.ID
				delta.AttemptID = attempt.ID
				delta.MessageID = attempt.MessageID
				if delta.Type == "" {
					delta.Type = "assistant.delta"
				}
				r.bus.emit(delta)
			})
			if r.ctx.Err() != nil || guardFailed.Load() {
				return
			}
			if shouldStop() {
				break
			}
			if err == nil {
				if !request.Debug {
					response.ReasoningSummary = ""
					response.ReasoningTokens = 0
				}
				if len(response.ToolCalls) > 0 {
					if len(request.Tools) == 0 {
						err = core.Conflict("TOOLS_UNAVAILABLE", "no tools are configured")
					} else {
						err = r.store.CommitToolBatch(r.ctx, claim.Lease, attempt, response, request.Tools)
						if err == nil {
							advance = true
							break
						}
						if core.AsError(err).Code == "RUN_CANCELING" {
							break
						}
						if core.AsError(err).Code != "INVALID_TOOL_CALL" && core.AsError(err).Code != "INVALID_TOOL_BATCH" {
							return
						}
					}
				} else {
					if err = r.store.CommitResponse(r.ctx, claim.Lease, attempt, response); err != nil && r.ctx.Err() == nil {
						slog.Warn("commit model result failed", "run_id", claim.Run.ID, "code", core.AsError(err).Code)
					}
					return
				}
			}
			problem := core.AsError(err)
			if failErr := r.store.FailAttempt(r.ctx, claim.Lease, attempt.ID, problem); failErr != nil {
				return
			}
			if problem.Code == "MODEL_CONTEXT_OVERFLOW" {
				if markErr := r.store.MarkContextOverflow(r.ctx, claim.Lease); markErr != nil {
					if core.AsError(markErr).Code == "RUN_CANCELING" {
						break
					}
					finish("failed", core.AsError(markErr))
					return
				}
				advance = true
				break
			}
			if !problem.Retryable || used+1 >= maxAttempts {
				finish("failed", problem)
				return
			}
			delay := 50 * time.Millisecond * time.Duration(1<<min(used, 4))
			select {
			case <-ctx.Done():
			case <-time.After(delay):
			}
		}
		if advance || shouldStop() {
			continue
		}
		finish("failed", core.Conflict("ATTEMPT_BUDGET_EXCEEDED", "model attempt budget exhausted"))
		return
	}
}
func deadlineError() *core.Error {
	return &core.Error{Code: "RUN_DEADLINE_EXCEEDED", Message: "run duration budget exhausted", HTTPStatus: 409, Stage: "runtime"}
}
