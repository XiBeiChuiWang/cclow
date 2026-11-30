package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"log/slog"
	"path/filepath"
	"sync"
	"time"
)

func (m *Manager) DataRoot() (string, error) {
	var cfg config.Config
	if e := json.Unmarshal(m.base, &cfg); e != nil {
		return "", e
	}
	if cfg.Environment.DataRoot == "" {
		return "", fmt.Errorf("environment data_root is required")
	}
	return filepath.Abs(cfg.Environment.DataRoot)
}
func (m *Manager) CreateManagementJob(ctx context.Context, p core.Principal, kind, target string, request json.RawMessage, key string) (core.ManagementJob, bool, error) {
	return m.Store.CreateManagementJob(ctx, p, kind, target, request, key)
}

type ManagementHandler func(context.Context, core.ManagementJob, func(string)) (map[string]any, error)
type ManagementWorker struct {
	manager  *Manager
	handlers map[string]ManagementHandler
	mu       sync.Mutex
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	started  bool
	once     sync.Once
	owner    string
}

func NewManagementWorker(m *Manager) *ManagementWorker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &ManagementWorker{manager: m, handlers: map[string]ManagementHandler{}, ctx: ctx, cancel: cancel, done: make(chan struct{}), owner: core.NewID("management_worker")}
	w.Handle("cli_install", m.installCLI)
	w.Handle(sharedCLIInstallKind, m.installSharedCLI)
	w.Handle("cli_check", m.checkCLIInventory)
	return w
}
func (w *ManagementWorker) Handle(kind string, h ManagementHandler) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.handlers[kind] = h
}
func (w *ManagementWorker) Once(ctx context.Context) (bool, error) {
	const ttl = 15 * time.Second
	j, e := w.manager.Store.ClaimManagementJob(ctx, w.owner, ttl)
	if e != nil || j == nil {
		return false, e
	}
	call, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	stop := make(chan struct{})
	done := make(chan struct{})
	var heartbeatErr error
	go func() {
		defer close(done)
		ticker := time.NewTicker(ttl / 3)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-call.Done():
				return
			case <-ticker.C:
				canceled, e := w.manager.Store.RenewManagementJob(call, *j, ttl)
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
	w.mu.Lock()
	handler := w.handlers[j.Kind]
	w.mu.Unlock()
	var result map[string]any
	var problem error
	if handler == nil {
		problem = core.Invalid("UNSUPPORTED_MANAGEMENT_JOB", "no handler registered for management task")
	} else {
		result, problem = handler(call, *j, func(line string) {
			if e := w.manager.Store.AppendManagementLog(call, *j, line); e != nil {
				cancel()
			}
		})
	}
	close(stop)
	<-done
	if problem == errSharedCLIPublished {
		// The publication transaction already completed this lease. Refresh
		// after stopping its heartbeat so polling does not interrupt the scan.
		if ctx.Err() == nil {
			_, _ = w.manager.SharedCLIInventory(ctx, true)
		}
		return true, nil
	}
	if errors.Is(problem, storemysql.ErrManagementPublicationUncertain) {
		return true, problem
	}
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	if heartbeatErr != nil {
		return true, heartbeatErr
	}
	if call.Err() != nil && problem == nil {
		problem = call.Err()
	}
	var safe *core.Error
	if problem != nil {
		p := core.AsError(problem)
		safe = &core.Error{Code: p.Code, Message: p.Message, HTTPStatus: p.HTTPStatus, Stage: "management"}
	}
	return true, w.manager.Store.CompleteManagementJob(ctx, *j, result, safe)
}
func (w *ManagementWorker) Start(parent context.Context) {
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
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			if w.ctx.Err() != nil {
				return
			}
			if _, e := w.Once(w.ctx); e != nil && w.ctx.Err() == nil {
				slog.Warn("management job poll failed", "code", core.AsError(e).Code)
			}
			select {
			case <-w.ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
func (w *ManagementWorker) Close(ctx context.Context) error {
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
