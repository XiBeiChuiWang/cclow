package scheduler

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"sync"
	"time"
)

type Repository interface {
	FireDueSchedule(context.Context, time.Time, core.ScheduleConfigResolver) (*core.ScheduleFiring, error)
}
type Options struct {
	PollInterval time.Duration
	Wake         func()
}
type Worker struct {
	store   Repository
	resolve core.ScheduleConfigResolver
	options Options
	ctx     context.Context
	cancel  context.CancelFunc
	start   sync.Once
	done    chan struct{}
}

func New(store Repository, resolve core.ScheduleConfigResolver, options Options) *Worker {
	if options.PollInterval <= 0 {
		options.PollInterval = time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Worker{store: store, resolve: resolve, options: options, ctx: ctx, cancel: cancel, done: make(chan struct{})}
}
func (w *Worker) Start(parent context.Context) {
	w.start.Do(func() {
		stop := context.AfterFunc(parent, w.cancel)
		go func() {
			defer close(w.done)
			defer stop()
			ticker := time.NewTicker(w.options.PollInterval)
			defer ticker.Stop()
			for {
				for i := 0; i < 20 && w.ctx.Err() == nil; i++ {
					f, e := w.Once(w.ctx, time.Now().UTC())
					if e != nil || f == nil {
						break
					}
				}
				select {
				case <-w.ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	})
}
func (w *Worker) Once(ctx context.Context, at time.Time) (*core.ScheduleFiring, error) {
	f, e := w.store.FireDueSchedule(ctx, at, w.resolve)
	if e == nil && f != nil && f.Status == "submitted" && w.options.Wake != nil {
		w.options.Wake()
	}
	return f, e
}
func (w *Worker) Close(ctx context.Context) error {
	w.cancel()
	w.start.Do(func() { close(w.done) })
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
