// Package delivery sends committed outcomes independently from Agent computation.
package delivery

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"log/slog"
	"sync"
	"time"
)

type DeliverySender interface {
	Send(context.Context, core.DeliveryClaim) (core.DeliveryOutcome, error)
}
type Options struct {
	PollInterval time.Duration
	Enabled      func(core.DeliveryClaim) bool
	Policy       func(context.Context, core.DeliveryClaim) (bool, error)
}
type deliveryQueue interface {
	ClaimDelivery(context.Context, string, time.Duration) (*core.DeliveryClaim, error)
	CompleteDelivery(context.Context, core.DeliveryClaim, core.DeliveryOutcome) error
}
type feedbackQueue struct{ core.FeishuFeedbackStore }

func (s feedbackQueue) ClaimDelivery(ctx context.Context, owner string, ttl time.Duration) (*core.DeliveryClaim, error) {
	return s.ClaimFeishuFeedback(ctx, owner, ttl)
}
func NewFeishuFeedbackWorker(s core.FeishuFeedbackStore, sender DeliverySender, o Options) *Worker {
	if o.PollInterval < 10*time.Millisecond {
		o.PollInterval = 100 * time.Millisecond
	}
	return NewWorker(feedbackQueue{s}, sender, o)
}

type Worker struct {
	store    deliveryQueue
	sender   DeliverySender
	options  Options
	owner    string
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	started  bool
	done     chan struct{}
	doneOnce sync.Once
}

func NewWorker(s deliveryQueue, sender DeliverySender, o Options) *Worker {
	if o.PollInterval < 10*time.Millisecond {
		o.PollInterval = 200 * time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Worker{store: s, sender: sender, options: o, owner: core.NewID("delivery_worker"), ctx: ctx, cancel: cancel, done: make(chan struct{})}
}
func (w *Worker) Once(ctx context.Context) (bool, error) {
	claim, e := w.store.ClaimDelivery(ctx, w.owner, 30*time.Second)
	if e != nil || claim == nil {
		return false, e
	}
	outcome := core.DeliveryOutcome{Status: "blocked", Error: core.Conflict("DELIVERY_TARGET_DISABLED", "delivery destination is disabled or retired")}
	enabled := w.options.Enabled == nil || w.options.Enabled(*claim)
	var policyErr error
	if w.options.Policy != nil {
		enabled, policyErr = w.options.Policy(ctx, *claim)
	}
	if policyErr != nil {
		outcome = core.DeliveryOutcome{Status: "retry", Error: &core.Error{Code: "DELIVERY_POLICY_UNAVAILABLE", Message: "delivery policy could not be read", HTTPStatus: 503, Retryable: true, Stage: "delivery"}}
	}
	if policyErr == nil && enabled {
		timeout := 15 * time.Second
		if core.IsFeishuFeedback(claim.EventType) {
			timeout = 4 * time.Second
		}
		call, cancel := context.WithTimeout(ctx, timeout)
		outcome, e = w.sender.Send(call, *claim)
		cancel()
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		if e != nil {
			outcome = core.DeliveryOutcome{Status: "retry", Error: &core.Error{Code: "DELIVERY_TRANSPORT_ERROR", Message: "delivery transport failed", HTTPStatus: 502, Stage: "delivery", Retryable: true}}
		}
	}
	return true, w.store.CompleteDelivery(ctx, *claim, outcome)
}
func (w *Worker) Start(parent context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.started || w.ctx.Err() != nil {
		return
	}
	w.started = true
	go func() {
		defer w.doneOnce.Do(func() { close(w.done) })
		stop := context.AfterFunc(parent, w.cancel)
		defer stop()
		timer := time.NewTicker(w.options.PollInterval)
		defer timer.Stop()
		for {
			if w.ctx.Err() != nil {
				return
			}
			if _, e := w.Once(w.ctx); e != nil && w.ctx.Err() == nil {
				slog.Warn("delivery poll failed", "code", core.AsError(e).Code)
			}
			select {
			case <-w.ctx.Done():
				return
			case <-timer.C:
			}
		}
	}()
}
func (w *Worker) Close(ctx context.Context) error {
	w.mu.Lock()
	w.cancel()
	if !w.started {
		w.doneOnce.Do(func() { close(w.done) })
	}
	w.mu.Unlock()
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
