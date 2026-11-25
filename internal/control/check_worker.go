package control

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"log/slog"
	"sync"
	"time"
)

type CheckWorkerOptions struct{ PollInterval, LeaseDuration time.Duration }
type CheckWorker struct {
	store   *storemysql.Store
	runner  *CheckRunner
	options CheckWorkerOptions
	owner   string
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	started bool
	done    chan struct{}
	once    sync.Once
}

func NewCheckWorker(s *storemysql.Store, r *CheckRunner, o CheckWorkerOptions) *CheckWorker {
	if o.PollInterval <= 0 {
		o.PollInterval = 200 * time.Millisecond
	}
	if o.LeaseDuration <= 0 {
		o.LeaseDuration = 15 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &CheckWorker{store: s, runner: r, options: o, owner: core.NewID("check_worker"), ctx: ctx, cancel: cancel, done: make(chan struct{})}
}
func (w *CheckWorker) Once(ctx context.Context) (bool, error) {
	job, e := w.store.ClaimCheck(ctx, w.owner, w.options.LeaseDuration)
	if e != nil || job == nil {
		return false, e
	}
	call, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	heartbeatDone := make(chan struct{})
	heartbeatStop := make(chan struct{})
	var heartbeatErr error
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(w.options.LeaseDuration / 3)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatStop:
				return
			case <-ctx.Done():
				cancel()
				return
			case <-ticker.C:
				canceled, e := w.store.RenewCheck(ctx, *job, w.options.LeaseDuration)
				if e != nil {
					heartbeatErr = e
					cancel()
					return
				}
				if canceled {
					cancel()
					return
				}
			}
		}
	}()
	result, problem := w.runner.Run(call, *job)
	close(heartbeatStop)
	<-heartbeatDone
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	if heartbeatErr != nil {
		return true, heartbeatErr
	}
	var safe *core.Error
	if problem != nil {
		p := core.AsError(problem)
		safe = &core.Error{Code: p.Code, Message: "resource check failed; inspect configuration and dependency availability", HTTPStatus: p.HTTPStatus, Stage: "check", Retryable: p.Retryable}
	}
	return true, w.store.CompleteCheck(ctx, *job, result, safe)
}
func (w *CheckWorker) Start(parent context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.started || w.ctx.Err() != nil {
		return
	}
	w.started = true
	go func() {
		defer w.once.Do(func() { close(w.done) })
		stop := context.AfterFunc(parent, w.cancel)
		defer stop()
		ticker := time.NewTicker(w.options.PollInterval)
		defer ticker.Stop()
		for {
			if w.ctx.Err() != nil {
				return
			}
			if _, e := w.Once(w.ctx); e != nil && w.ctx.Err() == nil {
				slog.Warn("resource check poll failed", "code", core.AsError(e).Code)
			}
			select {
			case <-w.ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
func (w *CheckWorker) Close(ctx context.Context) error {
	w.mu.Lock()
	w.cancel()
	if !w.started {
		w.once.Do(func() { close(w.done) })
	}
	w.mu.Unlock()
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
