// Package agent advances durable runs independently of request lifetimes.
package agent

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type Options struct {
	MaxActive     int
	PollInterval  time.Duration
	LeaseDuration time.Duration
}
type Runtime struct {
	store     core.Store
	provider  core.ModelProvider
	options   Options
	owner     string
	ctx       context.Context
	cancel    context.CancelFunc
	startOnce sync.Once
	closeOnce sync.Once
	wg        sync.WaitGroup
	stopped   chan struct{}
	wake      chan struct{}
	bus       eventBus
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
	return &Runtime{store: store, provider: provider, options: options, owner: core.NewID("instance"), ctx: ctx, cancel: cancel, stopped: make(chan struct{}), wake: make(chan struct{}, 1)}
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
	deadline := claim.Run.StartedAt.Add(time.Duration(claim.Config.MaxRunSeconds) * time.Second)
	if claim.Config.MaxRunSeconds <= 0 {
		deadline = claim.Run.StartedAt.Add(10 * time.Minute)
	}
	ctx, cancel := context.WithDeadline(r.ctx, deadline)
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
	if claim.Run.CancelRequested {
		finish("canceled", nil)
		return
	}
	if ctx.Err() != nil {
		finish("failed", &core.Error{Code: "RUN_DEADLINE_EXCEEDED", Message: "run duration budget exhausted", HTTPStatus: 409, Stage: "runtime"})
		return
	}
	history, err := r.store.Admit(r.ctx, claim.Lease)
	if err != nil {
		if core.AsError(err).Code == "RUN_CANCELING" {
			finish("canceled", nil)
		} else if core.AsError(err).Code == "HISTORY_LIMIT_EXCEEDED" {
			finish("failed", core.AsError(err))
		}
		return
	}
	request := core.ModelRequest{Config: claim.Config.Model, Messages: []core.ModelMessage{}}
	if claim.Config.SystemPrompt != "" {
		request.Messages = append(request.Messages, core.ModelMessage{Role: "system", Content: claim.Config.SystemPrompt})
	}
	for _, m := range history {
		request.Messages = append(request.Messages, core.ModelMessage{Role: m.Role, Content: core.Input{Content: m.Content}.Text(), ReasoningContent: m.ReasoningContent, ToolCalls: m.ToolCalls, ToolCallID: m.ToolCallID})
	}
	maxAttempts := claim.Config.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	for used := claim.Run.AttemptCount; used < maxAttempts; used++ {
		if r.ctx.Err() != nil || guardFailed.Load() {
			return
		}
		if userCanceled.Load() {
			finish("canceled", nil)
			return
		}
		if ctx.Err() != nil {
			finish("failed", &core.Error{Code: "RUN_DEADLINE_EXCEEDED", Message: "run duration budget exhausted", HTTPStatus: 409, Stage: "runtime"})
			return
		}
		attempt, err := r.store.StartAttempt(r.ctx, claim.Lease, request)
		if err != nil {
			code := core.AsError(err).Code
			if code == "RUN_CANCELING" {
				finish("canceled", nil)
			} else if code == "ATTEMPT_BUDGET_EXCEEDED" {
				finish("failed", core.AsError(err))
			}
			return
		}
		response, err := r.provider.Generate(ctx, request, func(delta core.Delta) {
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
		if userCanceled.Load() {
			finish("canceled", nil)
			return
		}
		if err == nil && len(response.ToolCalls) > 0 {
			err = &core.Error{Code: "TOOLS_UNAVAILABLE", Message: "tool execution is not enabled in this release", HTTPStatus: 409, Stage: "runtime"}
		}
		if err == nil {
			if commitErr := r.store.CommitResponse(r.ctx, claim.Lease, attempt, response); commitErr != nil {
				slog.Warn("commit model result failed", "run_id", claim.Run.ID, "code", core.AsError(commitErr).Code)
			}
			return
		}
		problem := core.AsError(err)
		if ctx.Err() != nil {
			problem = &core.Error{Code: "RUN_DEADLINE_EXCEEDED", Message: "run duration budget exhausted", HTTPStatus: 409, Stage: "runtime"}
		}
		if failErr := r.store.FailAttempt(r.ctx, claim.Lease, attempt.ID, problem); failErr != nil {
			return
		}
		if !problem.Retryable || used+1 >= maxAttempts {
			finish("failed", problem)
			return
		}
		delay := 50 * time.Millisecond * time.Duration(1<<min(used, 4))
		select {
		case <-ctx.Done():
			if userCanceled.Load() {
				finish("canceled", nil)
			} else if r.ctx.Err() == nil && !guardFailed.Load() {
				finish("failed", &core.Error{Code: "RUN_DEADLINE_EXCEEDED", Message: "run duration budget exhausted", HTTPStatus: 409, Stage: "runtime"})
			}
			return
		case <-time.After(delay):
		}
	}
	finish("failed", core.Conflict("ATTEMPT_BUDGET_EXCEEDED", "model attempt budget exhausted"))
}
