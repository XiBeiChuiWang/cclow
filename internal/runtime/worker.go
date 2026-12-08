package runtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type Files interface {
	OpenFile(context.Context, string, string, string) (domain.File, io.ReadCloser, error)
}
type Worker struct {
	Store                   application.Store
	Model                   domain.Model
	Local                   domain.Executor
	MCP                     domain.Executor
	ScheduleTools           domain.Executor
	Users                   *application.UserService
	Secrets                 domain.CredentialResolver
	Accounts                application.CLIAccountResolver
	CLIAuthRequired         func(domain.Run, domain.ToolDefinition) string
	Files                   Files
	Bus                     *Bus
	Workers                 int
	LeaseTime               time.Duration
	StopFeishuOnUnknownTool bool
}

func NewID(prefix string) string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
func (w *Worker) Start(ctx context.Context) <-chan struct{} {
	n := w.Workers
	if n <= 0 {
		n = 4
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			owner := NewID("worker")
			for ctx.Err() == nil {
				err := w.ProcessNext(ctx, owner)
				if err == nil {
					continue
				}
				if !errors.Is(err, domain.ErrNotFound) && !errors.Is(err, domain.ErrLease) && !errors.Is(err, context.Canceled) {
					slog.Warn("worker step", "error", err)
				}
				select {
				case <-ctx.Done():
				case <-time.After(120 * time.Millisecond):
				}
			}
		}()
	}
	go func() { wg.Wait(); close(done) }()
	return done
}
func (w *Worker) leaseTime() time.Duration {
	if w.LeaseTime >= 3*time.Second {
		return w.LeaseTime
	}
	return 30 * time.Second
}
func (w *Worker) ProcessNext(ctx context.Context, owner string) error {
	lease, r, e := w.Store.Claim(ctx, owner, w.leaseTime())
	if e != nil {
		return e
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := make(chan struct{})
	defer close(stop)
	go w.watch(work, stop, cancel, lease)
	// Reconcile effects before checking budgets or cancellation.
	if e = w.recover(ctx, lease, &r); e != nil || r.Status != "running" {
		return e
	}
	for ctx.Err() == nil {
		if e = w.reload(ctx, lease, &r); e != nil {
			return e
		}
		if r.CancelRequested {
			return w.finish(ctx, lease, &r, "canceled", "", nil)
		}
		if r.Status != "running" {
			return nil
		}
		if err := w.validateRunIdentity(ctx, r); err != nil {
			return w.finishIdentityError(ctx, lease, &r, err)
		}
		// A manual compaction may already have committed its summary before
		// the worker lost its lease or stopped before marking it complete.
		if r.Kind == "compaction" && r.Compactions > 0 {
			return w.finish(ctx, lease, &r, "succeeded", "", nil)
		}
		if reply := completedScheduleReply(r); reply != "" {
			msg := domain.Message{ID: NewID("msg"), RunID: r.ID, Role: "assistant", Text: reply}
			return w.finish(ctx, lease, &r, "succeeded", "", &msg)
		}
		current, e := w.settings(ctx, r)
		if e != nil {
			return w.fail(ctx, lease, &r, "CONFIGURATION_ERROR", e.Error())
		}
		a, cfg, p := current.Agent, current.Model, current.Policy
		deadline := time.Now().Add(time.Duration(p.MaxSeconds) * time.Second)
		if r.DeadlineAt != nil {
			deadline = r.DeadlineAt.Add(time.Duration(r.PausedForSeconds) * time.Second)
		}
		if time.Until(deadline) <= 0 {
			return w.fail(ctx, lease, &r, "RUN_DEADLINE_EXCEEDED", "Agent execution budget exhausted")
		}
		if i := firstPending(r.Tools); i >= 0 {
			if i >= p.MaxToolCalls {
				return w.fail(ctx, lease, &r, "TOOL_LIMIT_EXCEEDED", "Agent tool call limit reached")
			}
			tc, stopTool := context.WithDeadline(work, deadline)
			e = w.runTool(ctx, tc, lease, &r, i)
			stopTool()
			if errors.Is(e, domain.ErrConfigurationChanged) || errors.Is(e, domain.ErrConflict) {
				continue
			}
			if e != nil {
				return e
			}
			if r.Status != "running" {
				return nil
			}
			continue
		}
		msgs, sum, e := w.Store.History(ctx, r.Tenant, r.ConversationID)
		if e != nil {
			return e
		}
		var history []domain.Message
		for _, m := range msgs {
			if m.Seq > sum.Through {
				history = append(history, m)
			}
		}
		if r.Kind == "compaction" {
			if countPurpose(r, "summary") >= p.MaxCompactions {
				return w.fail(ctx, lease, &r, "COMPACTION_LIMIT_EXCEEDED", "Agent compaction attempt limit reached")
			}
			if e = w.compact(ctx, work, lease, &r, current, history, sum, 1, deadline); e != nil {
				if errors.Is(e, errCanceled) {
					return w.finish(ctx, lease, &r, "canceled", "", nil)
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return w.fail(ctx, lease, &r, "COMPACTION_FAILED", e.Error())
			}
			return w.finish(ctx, lease, &r, "succeeded", "", nil)
		}
		if countPurpose(r, "main") >= p.MaxModelCalls {
			return w.fail(ctx, lease, &r, "MODEL_LIMIT_EXCEEDED", "Agent model call limit reached")
		}
		key, e := w.secret(ctx, current.ModelResource, cfg.Secret)
		if e != nil {
			return w.fail(ctx, lease, &r, "MODEL_AUTH_REQUIRED", e.Error())
		}
		defs, e := w.definitions(ctx, r, a)
		if e != nil {
			return w.fail(ctx, lease, &r, "CAPABILITY_CONFIGURATION", e.Error())
		}
		req := domain.ModelRequest{Config: cfg, Credential: key, Prompt: a.Prompt, Messages: projectMessages(history), Tools: defs, MaxOutput: p.MaxOutput}
		if sum.Text != "" {
			req.Prompt += "\n\nConversation summary:\n" + sum.Text
		}
		attachCtx, stopAttach := context.WithDeadline(work, deadline)
		e = w.attach(attachCtx, r, &req)
		stopAttach()
		if e != nil {
			return w.fail(ctx, lease, &r, "MODEL_INPUT_UNSUPPORTED", e.Error())
		}
		size := inputSize(req)
		limit := InputBudget(p)
		if size > limit*p.CompactAtPercent/100 && countPurpose(r, "summary") < p.MaxCompactions && CompactionCut(history, 2) > 0 {
			if e = w.compact(ctx, work, lease, &r, current, history, sum, 2, deadline); e == nil {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(e, domain.ErrLease) {
				return e
			}
		}
		if size > limit {
			return w.fail(ctx, lease, &r, "CONTEXT_LIMIT_EXCEEDED", "Current input exceeds the configured model context budget")
		}
		at := domain.Attempt{ID: NewID("attempt"), AgentVersion: current.AgentResource.Version, ModelVersion: current.ModelResource.Version, Model: cfg.Model, State: "running", Purpose: "main", StartedAt: time.Now().UTC()}
		if e = w.change(ctx, lease, &r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
			if n.CancelRequested {
				return nil, nil, nil, errCanceled
			}
			n.Attempts = append(n.Attempts, at)
			return nil, nil, nil, nil
		}); e != nil {
			if errors.Is(e, errCanceled) {
				return w.finish(ctx, lease, &r, "canceled", "", nil)
			}
			return e
		}
		modelCtx, stopModel := context.WithDeadline(work, deadline)
		res, me := w.Model.Generate(modelCtx, req, func(s string) {
			if w.Bus != nil && s != "" {
				w.Bus.Publish(r.Tenant, r.ConversationID, domain.Event{RunID: r.ID, Type: "assistant.text_delta", Data: map[string]string{"attempt_id": at.ID, "delta": s}, At: time.Now().UTC()})
			}
		})
		stopModel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e = w.reload(ctx, lease, &r); e != nil {
			return e
		}
		if r.CancelRequested {
			return w.finish(ctx, lease, &r, "canceled", "", nil)
		}
		if me != nil {
			if e = w.endAttempt(ctx, lease, &r, at.ID, "failed"); e != nil {
				return e
			}
			if err := work.Err(); err != nil {
				return err
			}
			if time.Now().After(deadline) {
				return w.fail(ctx, lease, &r, "RUN_DEADLINE_EXCEEDED", "Agent execution budget exhausted")
			}
			if ctxBudgetError(me) && CompactionCut(history, 1) > 0 {
				next, settingsErr := w.settings(ctx, r)
				if settingsErr != nil {
					return w.fail(ctx, lease, &r, "CONFIGURATION_ERROR", settingsErr.Error())
				}
				if countPurpose(r, "summary") < next.Policy.MaxCompactions {
					e = w.compact(ctx, work, lease, &r, next, history, sum, 1, deadline)
					switch {
					case e == nil:
						continue
					case errors.Is(e, domain.ErrLease):
						return e
					case errors.Is(e, errCanceled):
						return w.finish(ctx, lease, &r, "canceled", "", nil)
					}
				}
			}
			var re interface{ Retryable() bool }
			if errors.As(me, &re) && re.Retryable() && countPurpose(r, "main") < p.MaxModelCalls {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(150 * time.Millisecond):
				}
				continue
			}
			return w.fail(ctx, lease, &r, "MODEL_FAILED", me.Error())
		}
		if len(res.Calls) == 0 {
			if strings.TrimSpace(res.Text) == "" {
				return w.fail(ctx, lease, &r, "MODEL_EMPTY", "Model returned no answer")
			}
			msg := domain.Message{ID: NewID("msg"), RunID: r.ID, Role: "assistant", Text: res.Text}
			return w.finish(ctx, lease, &r, "succeeded", "", &msg)
		}
		if len(r.Tools)+len(res.Calls) > p.MaxToolCalls {
			return w.fail(ctx, lease, &r, "TOOL_LIMIT_EXCEEDED", "Model requested more tools than the remaining Agent budget")
		}
		byName := make(map[string]domain.ToolDefinition, len(defs))
		for _, d := range defs {
			byName[d.Name] = d
		}
		ids := map[string]bool{}
		for _, c := range r.Tools {
			ids[c.ID] = true
		}
		for i := range res.Calls {
			c := &res.Calls[i]
			// Provider call IDs link requests on the wire; preserve them when unique.
			if c.ID == "" || ids[c.ID] {
				return w.fail(ctx, lease, &r, "INVALID_TOOL_CALL", "Model returned an empty or repeated call ID")
			}
			ids[c.ID] = true
			c.Definition = byName[c.Name]
			c.State = "pending"
		}
		e = w.change(ctx, lease, &r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
			if n.CancelRequested {
				return nil, nil, nil, errCanceled
			}
			setAttempt(n, at.ID, "succeeded")
			n.Tools = append(n.Tools, res.Calls...)
			return []domain.Message{{ID: NewID("msg"), RunID: n.ID, Role: "assistant", Text: res.Text, Tools: res.Calls}}, nil, nil, nil
		})
		if errors.Is(e, errCanceled) {
			return w.finish(ctx, lease, &r, "canceled", "", nil)
		}
		if e != nil {
			return e
		}
	}
	return ctx.Err()
}

func (w *Worker) watch(ctx context.Context, stop <-chan struct{}, cancel context.CancelFunc, l domain.Lease) {
	ping := time.NewTicker(w.leaseTime() / 3)
	defer ping.Stop()
	poll := time.NewTicker(150 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-ping.C:
			if w.Store.Renew(ctx, l, w.leaseTime()) != nil {
				cancel()
				return
			}
		case <-poll.C:
			r, e := w.Store.GetRun(ctx, domain.Principal{Tenant: l.Tenant}, l.RunID)
			if e == nil && r.CancelRequested {
				cancel()
				return
			}
		}
	}
}
func (w *Worker) reload(ctx context.Context, l domain.Lease, r *domain.Run) error {
	v, e := w.Store.GetRun(ctx, domain.Principal{Tenant: l.Tenant}, l.RunID)
	if e == nil {
		*r = v
	}
	return e
}

type stateEdit func(*domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error)

var errCanceled = errors.New("cancellation was requested")

func (w *Worker) change(ctx context.Context, l domain.Lease, r *domain.Run, f stateEdit) error {
	for i := 0; i < 4; i++ {
		next := *r
		next.Tools = append([]domain.ToolCall(nil), r.Tools...)
		next.Attempts = append([]domain.Attempt(nil), r.Attempts...)
		next.Files = append([]domain.File(nil), r.Files...)
		m, ev, s, e := f(&next)
		if e != nil {
			return e
		}
		v, e := w.Store.Step(ctx, l, next, m, ev, s)
		if errors.Is(e, domain.ErrConflict) {
			if e = w.reload(ctx, l, r); e != nil {
				return e
			}
			continue
		}
		if e == nil {
			*r = v
		}
		return e
	}
	return domain.ErrConflict
}
func (w *Worker) finish(ctx context.Context, l domain.Lease, r *domain.Run, state, reason string, msg *domain.Message) error {
	return w.change(ctx, l, r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
		status := state
		if n.CancelRequested {
			status = "canceled"
		}
		n.Status = status
		n.Error = reason
		if status == "canceled" {
			n.Error = ""
			n.ErrorCode = ""
		}
		for i := range n.Attempts {
			if n.Attempts[i].State == "running" {
				st := status
				if st != "succeeded" && st != "failed" {
					st = "interrupted"
				}
				setAttempt(n, n.Attempts[i].ID, st)
			}
		}
		var messages []domain.Message
		if status == "succeeded" && msg != nil {
			n.Result = msg
			messages = append(messages, *msg)
		}
		if status == "canceled" || status == "failed" {
			messages = append(messages, skip(n, 0, "未执行：任务已结束")...)
		}
		return messages, nil, nil, nil
	})
}
func (w *Worker) fail(ctx context.Context, l domain.Lease, r *domain.Run, code, reason string) error {
	return w.change(ctx, l, r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
		n.Status = "failed"
		n.ErrorCode = code
		n.Error = trimUTF8(reason, 1000)
		if n.CancelRequested {
			n.Status = "canceled"
			n.ErrorCode = ""
			n.Error = ""
		}
		for i := range n.Attempts {
			if n.Attempts[i].State == "running" {
				setAttempt(n, n.Attempts[i].ID, n.Status)
			}
		}
		return skip(n, 0, "未执行：任务已结束"), nil, nil, nil
	})
}
func setAttempt(r *domain.Run, id, state string) {
	for i := range r.Attempts {
		if r.Attempts[i].ID == id {
			t := time.Now().UTC()
			r.Attempts[i].State = state
			r.Attempts[i].FinishedAt = &t
			return
		}
	}
}
func countPurpose(r domain.Run, p string) int {
	n := 0
	for _, a := range r.Attempts {
		if a.Purpose == p {
			n++
		}
	}
	return n
}
func (w *Worker) endAttempt(ctx context.Context, l domain.Lease, r *domain.Run, id, state string) error {
	return w.change(ctx, l, r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
		setAttempt(n, id, state)
		return nil, nil, nil, nil
	})
}
func (w *Worker) secret(ctx context.Context, resource domain.Resource, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	if w.Secrets == nil {
		return "", fmt.Errorf("credential unavailable")
	}
	if resolver, ok := w.Secrets.(interface {
		SecretForResource(context.Context, domain.Resource, string) (string, error)
	}); ok {
		return resolver.SecretForResource(ctx, resource, ref)
	}
	if strings.HasPrefix(ref, "owned:") {
		return "", fmt.Errorf("resource credential revision is unavailable")
	}
	return w.Secrets.Secret(ctx, resource.Tenant, ref)
}

type resolvedAgent struct {
	AgentResource domain.Resource
	ModelResource domain.Resource
	Agent         domain.Agent
	Model         domain.ModelConfig
	Policy        domain.Policy
}

func (w *Worker) settings(ctx context.Context, r domain.Run) (resolvedAgent, error) {
	var current resolvedAgent
	if err := w.projectEnabled(ctx, r.Tenant); err != nil {
		return current, err
	}
	agent, err := w.Store.GetResource(ctx, r.Tenant, "agent", r.AgentID, 0)
	if err != nil || !agent.Enabled {
		return current, fmt.Errorf("Agent unavailable")
	}
	current.AgentResource = agent
	if err = json.Unmarshal(agent.Data, &current.Agent); err != nil {
		return current, err
	}
	model, err := w.resource(ctx, r.Tenant, "model", current.Agent.Model, 0)
	if err != nil {
		return current, err
	}
	current.ModelResource = model
	if err = json.Unmarshal(model.Data, &current.Model); err != nil {
		return current, err
	}
	current.Policy, err = EffectivePolicy(current.Agent.Policy, current.Model.ContextWindow)
	return current, err
}

func (w *Worker) projectEnabled(ctx context.Context, tenant string) error {
	project, err := w.Store.GetResource(ctx, "", "tenant", tenant, 0)
	if err != nil {
		return err
	}
	if !project.Enabled {
		return fmt.Errorf("project is disabled")
	}
	return nil
}
