package httpapi

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"strconv"
	"strings"
	"time"
)

func (a *api) registerDiagnostics(h *server.Hertz) {
	h.PATCH("/v1/conversations/:conversation_id", a.wrap(a.patchConversation))
	h.GET("/v1/runs/:run_id/model-attempts", a.wrap(a.modelAttempts))
	h.GET("/v1/runs/:run_id/tool-invocations", a.wrap(a.toolInvocations))
	h.GET("/v1/tool-invocations/:invocation_id", a.wrap(a.toolInvocation))
	h.GET("/v1/tool-invocations/:invocation_id/logs", a.wrap(a.toolLogs))
	h.GET("/v1/workspaces", a.wrap(a.workspaces))
	h.GET("/v1/workspaces/:workspace_id", a.wrap(a.workspace))
}
func (a *api) patchConversation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	if _, e := a.conversation(ctx, p, c.Param("conversation_id")); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if !strings.HasPrefix(string(c.Request.Header.ContentType()), "application/merge-patch+json") {
		return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "application/merge-patch+json required", HTTPStatus: 415}
	}
	if len(c.Request.Body()) > 1<<20 {
		return &core.Error{Code: "REQUEST_TOO_LARGE", Message: "JSON request exceeds 1 MiB", HTTPStatus: 413}
	}
	var patch core.ConversationPatch
	if e = control.Decode(c.Request.Body(), &patch); e != nil {
		return e
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(c.Request.Body(), &raw) != nil || raw == nil {
		return core.Invalid("INVALID_PATCH", "JSON object required")
	}
	if string(raw["title"]) == "null" {
		empty := ""
		patch.Title = &empty
	}
	if string(raw["metadata"]) == "null" {
		empty := map[string]json.RawMessage{}
		patch.Metadata = &empty
	}
	if string(raw["status"]) == "null" {
		return core.Invalid("INVALID_STATUS", "status cannot be removed")
	}
	expected := string(c.Request.Header.Peek("If-Match"))
	if expected == "" {
		return core.Precondition(true)
	}
	result, replayed, e := a.control.Store.PatchConversation(ctx, p, c.Param("conversation_id"), expected, key, patch)
	if e != nil {
		return e
	}
	replay(c, replayed)
	etag(c, result)
	writeJSON(c, 200, result)
	return nil
}
func (a *api) modelAttempts(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	run, e := a.run(ctx, p, c.Param("run_id"))
	if e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	items, e := a.control.Store.ModelAttemptViews(ctx, p.TenantID, run.ID, o)
	if e == nil {
		writeJSON(c, 200, items)
	}
	return e
}
func (a *api) toolInvocations(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	run, e := a.run(ctx, p, c.Param("run_id"))
	if e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	items, e := a.control.Store.ToolInvocationViews(ctx, p.TenantID, run.ID, run.Status, o)
	if e == nil {
		writeJSON(c, 200, items)
	}
	return e
}
func (a *api) scopedTool(ctx context.Context, p core.Principal, id string) (core.ToolInvocation, core.Run, error) {
	if e := a.management(); e != nil {
		return core.ToolInvocation{}, core.Run{}, e
	}
	v, e := a.control.Store.GetRawToolInvocation(ctx, p.TenantID, id)
	if e != nil {
		return v, core.Run{}, e
	}
	run, e := a.run(ctx, p, v.RunID)
	return v, run, e
}
func (a *api) toolInvocation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	tool, run, e := a.scopedTool(ctx, p, c.Param("invocation_id"))
	if e != nil {
		return e
	}
	view := core.ProjectTool(tool, run.Status)
	history, e := a.control.Store.ToolExecutionAttempts(ctx, p.TenantID, tool.ID)
	if e != nil {
		return e
	}
	view.ExecutionAttempts = history
	view.AttemptHistoryLimited = len(history) >= 100
	writeJSON(c, 200, view)
	return nil
}
func (a *api) toolLogs(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	tool, _, e := a.scopedTool(ctx, p, c.Param("invocation_id"))
	if e != nil {
		return e
	}
	offset := int64(0)
	if c.Query("offset") != "" {
		offset, e = strconv.ParseInt(c.Query("offset"), 10, 64)
		if e != nil || offset < 0 {
			return core.Invalid("INVALID_OFFSET", "offset must be nonnegative")
		}
	}
	n, e := limit(c)
	if e != nil {
		return e
	}
	logs, e := a.control.Store.ToolLogs(ctx, tool, offset, n)
	if e == nil {
		writeJSON(c, 200, logs)
	}
	return e
}
func (a *api) workspaceStats(ctx context.Context, w *core.Workspace) {
	stats := environment.WorkspaceStatistics(ctx, a.cfg.Environment.DataRoot, w.TenantID, w.ConversationID)
	w.Storage = &stats
}
func (a *api) workspaces(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	page, e := a.control.Store.ListWorkspaces(ctx, p, o)
	if e != nil {
		return e
	}
	statsCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for i := range page.Items {
		a.workspaceStats(statsCtx, &page.Items[i])
	}
	writeJSON(c, 200, page)
	return nil
}
func (a *api) workspace(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	w, e := a.control.Store.GetWorkspace(ctx, p, c.Param("workspace_id"))
	if e != nil {
		return e
	}
	a.workspaceStats(ctx, &w)
	writeJSON(c, 200, w)
	return nil
}
