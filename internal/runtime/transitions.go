package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func firstPending(calls []domain.ToolCall) int {
	for i, c := range calls {
		if c.State == "pending" {
			return i
		}
	}
	return -1
}
func skip(r *domain.Run, first int, reason string) []domain.Message {
	var out []domain.Message
	for i := first; i < len(r.Tools); i++ {
		c := &r.Tools[i]
		if c.State == "pending" {
			c.State = "skipped"
			c.Result = reason
			out = append(out, toolMessage(r.ID, *c))
		}
	}
	return out
}
func toolMessage(runID string, c domain.ToolCall) domain.Message {
	return domain.Message{ID: NewID("msg"), RunID: runID, Role: "tool", ToolID: c.ID, Text: c.Result}
}
func (w *Worker) executor(kind string) domain.Executor {
	switch kind {
	case "mcp":
		return w.MCP
	case scheduleToolKind:
		return w.ScheduleTools
	default:
		return w.Local
	}
}

func (w *Worker) recover(ctx context.Context, l domain.Lease, r *domain.Run) error {
	for _, at := range r.Attempts {
		if at.State == "running" {
			if e := w.endAttempt(ctx, l, r, at.ID, "interrupted"); e != nil {
				return e
			}
		}
	}
	for i, c := range r.Tools {
		if c.State != "executing" {
			continue
		}
		outcome := domain.ToolResult{State: "unknown", Text: "原执行已获启动许可，但重启后无法核实结果"}
		if in, e := w.invocation(ctx, *r, c, false); e == nil {
			if ex := w.executor(c.Definition.Kind); ex != nil {
				if got, ok := ex.Inspect(ctx, in); ok {
					outcome = got
				}
			}
		}
		if e := w.toolResult(ctx, l, r, i, outcome); e != nil {
			return e
		}
		if r.Status != "running" {
			return nil
		}
	}
	return nil
}
func (w *Worker) runTool(ctx, execCtx context.Context, l domain.Lease, r *domain.Run, i int) error {
	c := r.Tools[i]
	if c.Definition.Kind == "" {
		return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "该工具未授权或不存在"})
	}
	var arguments map[string]any
	if e := json.Unmarshal(c.Arguments, &arguments); e != nil || arguments == nil {
		return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "工具参数必须为 JSON 对象"})
	}
	if len(c.Definition.Schema) > 0 {
		var schema jsonschema.Schema
		if e := json.Unmarshal(c.Definition.Schema, &schema); e != nil {
			return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "工具定义的参数 Schema 无效"})
		}
		resolved, e := schema.Resolve(nil)
		if e != nil {
			return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "工具定义的参数 Schema 无法解析"})
		}
		if e = resolved.Validate(arguments); e != nil {
			return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "工具参数不符合 Schema"})
		}
	}
	configVersion, e := w.Store.ConfigurationVersion(execCtx)
	if e != nil {
		return e
	}
	if c.Definition.Kind == "cli" {
		if scoped, ok := w.Accounts.(interface {
			CheckCLIInvocation(context.Context, domain.Run, domain.ToolCall) error
		}); ok {
			if err := scoped.CheckCLIInvocation(execCtx, *r, c); err != nil {
				return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: err.Error()})
			}
		}
	}
	if isScheduledPersonalCLI(*r, c.Definition) {
		if e := w.trackPersonalScheduleCLI(execCtx, *r, c.Definition); e != nil {
			return e
		}
	}
	in, e := w.invocation(execCtx, *r, c, true)
	if in.CLIInput != nil {
		defer clear(in.CLIInput.Secret)
	}
	if e != nil {
		if isScheduledPersonalCLI(*r, c.Definition) {
			if errors.Is(e, application.ErrCLIAuthRequired) {
				return w.pauseForPersonalAuthorization(ctx, l, r, c.Definition)
			}
			if errors.Is(e, domain.ErrUserDisabled) {
				return w.finishIdentityError(ctx, l, r, e)
			}
		}
		if errors.Is(e, application.ErrCLIAuthRequired) && w.CLIAuthRequired != nil {
			if hint := w.CLIAuthRequired(*r, c.Definition); hint != "" {
				return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "CLI_AUTH_REQUIRED: " + hint})
			}
		}
		return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: e.Error()})
	}
	if in.CLIResult != nil {
		return w.toolResult(ctx, l, r, i, *in.CLIResult)
	}
	ex := w.executor(c.Definition.Kind)
	if ex == nil {
		return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "执行适配器不可用"})
	}
	if r.CancelRequested {
		return w.finish(ctx, l, r, "canceled", "", nil)
	}
	next := *r
	next.Tools = append([]domain.ToolCall(nil), r.Tools...)
	next.Tools[i].State = "executing"
	next, e = w.Store.GrantTool(ctx, l, next, toolEvent(r.ID, next.Tools[i]), configVersion)
	if e != nil {
		return e
	}
	*r = next
	if execCtx.Err() != nil {
		return w.toolResult(ctx, l, r, i, domain.ToolResult{State: "failed", Text: "执行开始前已取消"})
	}
	in.Run = *r
	in.Call = r.Tools[i]
	res := ex.Execute(execCtx, in)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return w.toolResult(ctx, l, r, i, res)
}
func toolEvent(id string, c domain.ToolCall) domain.Event {
	return domain.Event{RunID: id, Type: "tool.status_changed", Data: map[string]string{"call_id": c.ID, "tool": c.Name, "status": c.State}}
}
func (w *Worker) toolResult(ctx context.Context, l domain.Lease, r *domain.Run, i int, res domain.ToolResult) error {
	return w.change(ctx, l, r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
		c := &n.Tools[i]
		if c.State != "pending" && c.State != "executing" {
			return nil, nil, nil, domain.ErrConflict
		}
		switch res.State {
		case "succeeded", "failed", "unknown":
		default:
			res.State = "unknown"
		}
		c.State = res.State
		c.Result = trimUTF8(res.Text, 128<<10)
		n.Files = append(n.Files, res.Files...)
		events := []domain.Event{toolEvent(n.ID, *c)}
		switch c.State {
		case "unknown":
			n.ErrorCode = "TOOL_RESULT_UNKNOWN"
			n.Error = trimUTF8(c.Result, 1000)
			now := time.Now()
			if n.Schedule != nil || w.StopFeishuOnUnknownTool && isFeishuChat(*n) {
				if n.DeadlineAt != nil && !now.Before(n.DeadlineAt.Add(time.Duration(n.PausedForSeconds)*time.Second)) {
					n.ErrorCode = "RUN_DEADLINE_EXCEEDED"
				}
				// End the turn without replaying the tool or claiming its side effects failed.
				n.Status = "failed"
				messages := []domain.Message{toolMessage(n.ID, *c)}
				messages = append(messages, skip(n, i+1, "未执行：上一工具结果无法确认，任务已停止")...)
				return messages, events, nil, nil
			}
			n.Status = "needs_attention"
			paused := now.UTC()
			n.PausedAt = &paused
			return nil, events, nil, nil
		case "failed":
			msg := []domain.Message{toolMessage(n.ID, *c)}
			msg = append(msg, skip(n, i+1, "未执行：同批上一工具失败")...)
			return msg, events, nil, nil
		default:
			return []domain.Message{toolMessage(n.ID, *c)}, events, nil, nil
		}
	})
}

func ctxBudgetError(e error) bool {
	if e == nil {
		return false
	}
	s := strings.ToLower(e.Error())
	return strings.Contains(s, "context_length_exceeded") || strings.Contains(s, "context window") || strings.Contains(s, "context_limit_exceeded")
}
func (w *Worker) compact(ctx, work context.Context, l domain.Lease, r *domain.Run, current resolvedAgent, history []domain.Message, sum domain.Summary, keep int, deadline time.Time) error {
	cut := CompactionCut(history, keep)
	if cut == 0 {
		return nil
	}
	mr, cfg := current.ModelResource, current.Model
	if current.Agent.SummaryModel != nil {
		v, e := w.resource(ctx, r.Tenant, "model", *current.Agent.SummaryModel, 0)
		if e != nil {
			return e
		}
		mr = v
		if e = json.Unmarshal(v.Data, &cfg); e != nil {
			return e
		}
	}
	key, e := w.secret(ctx, mr, cfg.Secret)
	if e != nil {
		return e
	}
	prompt := "Summarize the supplied conversation. Retain objectives, decisions, facts, identifiers, and outstanding actions. Do not invent facts."
	if r.Kind == "compaction" && r.Input.Text != "" {
		prompt += "\nFocus: " + trimUTF8(r.Input.Text, 600)
	}
	summaryPolicy, e := EffectivePolicy(domain.Policy{MaxContext: 65536}, cfg.ContextWindow)
	if e != nil {
		return e
	}
	maxOutput := min(1800, current.Policy.MaxOutput, summaryPolicy.MaxOutput)
	summaryPolicy.MaxOutput = maxOutput
	preamble := ""
	if sum.Text != "" {
		preamble = "Existing summary:\n" + sum.Text + "\nNew messages:\n"
	}
	count, transcript := summaryInput(history[:cut], InputBudget(summaryPolicy)-len(prompt)-len(preamble)-128)
	if count == 0 {
		return fmt.Errorf("the earliest whole conversation group does not fit in the summary model context")
	}
	at := domain.Attempt{ID: NewID("attempt"), AgentVersion: current.AgentResource.Version, ModelVersion: mr.Version, Model: cfg.Model, State: "running", Purpose: "summary", StartedAt: time.Now().UTC()}
	if e = w.change(ctx, l, r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
		if n.CancelRequested {
			return nil, nil, nil, errCanceled
		}
		n.Attempts = append(n.Attempts, at)
		return nil, nil, nil, nil
	}); e != nil {
		return e
	}
	mc, stop := context.WithDeadline(work, deadline)
	defer stop()
	res, e := w.Model.Generate(mc, domain.ModelRequest{Config: cfg, Credential: key, Prompt: prompt,
		Messages: []domain.Message{{Role: "user", Text: preamble + transcript}}, MaxOutput: maxOutput}, func(string) {})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil || strings.TrimSpace(res.Text) == "" {
		if x := w.endAttempt(ctx, l, r, at.ID, "failed"); x != nil {
			return x
		}
		if e != nil {
			return e
		}
		return fmt.Errorf("summary model returned no text")
	}
	next := domain.Summary{Text: trimUTF8(res.Text, 12000), Through: history[count-1].Seq}
	return w.change(ctx, l, r, func(n *domain.Run) ([]domain.Message, []domain.Event, *domain.Summary, error) {
		if n.CancelRequested {
			return nil, nil, nil, errCanceled
		}
		setAttempt(n, at.ID, "succeeded")
		n.Compactions++
		return nil, []domain.Event{{RunID: n.ID, Type: "context.compacted", Data: map[string]int64{"through_seq": next.Through}}}, &next, nil
	})
}

type workspaceInputs interface {
	PrepareWorkspaceInputs(context.Context, domain.Run, []domain.File) error
}

func (w *Worker) attach(ctx context.Context, r domain.Run, req *domain.ModelRequest) error {
	preparer, _ := w.Local.(workspaceInputs)
	req.Parts = map[string][]domain.DataPart{}
	for i := range req.Messages {
		msg := &req.Messages[i]
		var workspaceFiles []domain.File
		for _, a := range msg.Attachments {
			if w.Files == nil {
				return fmt.Errorf("file storage unavailable")
			}
			f, body, e := w.Files.OpenFile(ctx, r.Tenant, r.ConversationID, a.FileID)
			if e != nil {
				return fmt.Errorf("attachment %s is unavailable", a.FileID)
			}
			mimeType, _, _ := mime.ParseMediaType(f.MIME)
			isImage := strings.HasPrefix(mimeType, "image/")
			isPDF := mimeType == "application/pdf"
			multimodal := a.Mode == "model" || a.Mode == "both" || a.Mode == "" && (isImage || isPDF)
			if a.Mode != "model" {
				msg.Text += "\n[只读附件 " + f.WorkspaceInputPath(msg.RunID) + "]"
				workspaceFiles = append(workspaceFiles, f)
			}
			if !multimodal {
				body.Close()
				continue
			}
			if (!isImage || !req.Config.SupportsImage) && (!isPDF || !req.Config.SupportsPDF) {
				body.Close()
				if msg.RunID == r.ID {
					return fmt.Errorf("当前模型不支持文件 %s 的输入类型", f.Name)
				}
				msg.Text += "\n[早期附件 " + f.Name + "]"
				continue
			}
			p, e := io.ReadAll(io.LimitReader(body, 8<<20+1))
			body.Close()
			if e != nil || len(p) > 8<<20 {
				return fmt.Errorf("cannot read attachment %s within provider limit", f.Name)
			}
			req.Parts[msg.ID] = append(req.Parts[msg.ID], domain.DataPart{MIME: mimeType, Name: f.Name, Data: p})
		}
		if preparer != nil && len(workspaceFiles) > 0 {
			origin := domain.Run{ID: msg.RunID, Tenant: r.Tenant, ConversationID: r.ConversationID}
			if err := preparer.PrepareWorkspaceInputs(ctx, origin, workspaceFiles); err != nil {
				return fmt.Errorf("无法准备会话附件: %w", err)
			}
		}
	}
	return nil
}
