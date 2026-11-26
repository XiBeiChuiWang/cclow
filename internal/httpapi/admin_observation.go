package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"strconv"
)

func (a *adminAPI) getConversation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.conversation(ctx, p, c.Param("conversation_id"))
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, AdminConversationView(v))
	}
	return nil
}

func (a *adminAPI) listConversations(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	v, e := a.store.ListConversations(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, mapPage(v, func(c core.Conversation) AdminConversationView { return AdminConversationView(c) }))
	}
	return e
}

func (a *adminAPI) messages(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	n, e := limit(c)
	if e != nil {
		return e
	}
	after, e := parseMessageCursor(c.Query("cursor"), p, id)
	if e != nil {
		return e
	}
	items, e := a.store.Messages(ctx, p.TenantID, id, after, n+1)
	if e != nil {
		return e
	}
	out := core.Page[core.Message]{Items: items}
	if len(items) > n {
		out.Items = items[:n]
		out.HasMore = true
		seq, _ := strconv.ParseInt(out.Items[n-1].Seq, 10, 64)
		out.NextCursor = encodeMessageCursor(p, id, seq)
	}
	writeJSON(c, 200, out)
	return nil
}

func (a *adminAPI) snapshot(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	n, e := limit(c)
	if e != nil {
		return e
	}
	v, e := a.store.Snapshot(ctx, p.TenantID, id, n)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}

func (a *adminAPI) getRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.run(ctx, p, c.Param("run_id"))
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, AdminRunView(v))
	}
	return nil
}

func (a *adminAPI) listRuns(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	if o.ConversationID != "" {
		if _, e = a.conversation(ctx, p, o.ConversationID); e != nil {
			return e
		}
	}
	v, e := a.store.ListRuns(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, mapPage(v, func(r core.Run) AdminRunView { return AdminRunView(r) }))
	}
	return e
}

func (a *adminAPI) cancelRun(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if len(c.Request.Body()) > 0 {
		if e = body(c, &struct{}{}); e != nil {
			return e
		}
	}
	if _, e = a.run(ctx, p, c.Param("run_id")); e != nil {
		return e
	}
	v, dup, e := a.usecases.Cancel(ctx, p, c.Param("run_id"), key)
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	writeJSON(c, 202, AdminRunView(v))
	return nil
}

func (a *adminAPI) events(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	after, e := eventCursor(c)
	if e != nil {
		return e
	}
	n, e := limit(c)
	if e != nil {
		return e
	}
	v, e := a.store.Events(ctx, p.TenantID, id, after, n)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}

func (a *adminAPI) stream(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	after, e := eventCursor(c)
	if e != nil {
		return e
	}
	return a.streamConversation(ctx, c, p, after, func() error {
		current, purpose, e := a.credential(ctx, c)
		if e != nil {
			return e
		}
		if purpose != core.PurposeAdmin || !current.IsAdmin() || current.SubjectKey() != p.SubjectKey() {
			return core.Unauthorized()
		}
		current.TenantID = p.TenantID
		_, e = a.conversation(ctx, current, id)
		return e
	})
}

func (a *adminAPI) listCompactions(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	v, e := a.store.ListCompactions(ctx, p.TenantID, id, o)
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}

func (a *adminAPI) getCompaction(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	v, e := a.store.GetCompaction(ctx, p.TenantID, id, c.Param("compaction_id"))
	if e == nil {
		writeJSON(c, 200, v)
	}
	return e
}

func (a *adminAPI) getOperation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.operation(ctx, p, c.Param("operation_id"))
	if e == nil && (v.Kind == "resource_check" || v.Kind == "skill_refresh") && !configurationOperationAllowed(c, p) {
		return core.NotFound()
	}
	if e != nil {
		return e
	}
	if !etag(c, v) {
		writeJSON(c, 200, v)
	}
	return nil
}

func (a *adminAPI) cancelOperation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if len(c.Request.Body()) > 0 {
		if e = body(c, &struct{}{}); e != nil {
			return e
		}
	}
	v, e := a.operation(ctx, p, c.Param("operation_id"))
	if e == nil && (v.Kind == "resource_check" || v.Kind == "skill_refresh") && !configurationOperationAllowed(c, p) {
		return core.NotFound()
	}
	if e != nil {
		return e
	}
	if v.Kind == "resource_check" || v.Kind == "skill_refresh" {
		if e := a.management(); e != nil {
			return e
		}
		v, dup, e := a.control.Store.CancelCheck(ctx, p, v.ID, key)
		if e != nil {
			return e
		}
		replay(c, dup)
		writeJSON(c, 202, v)
		return nil
	}
	if v.Kind != "compaction" {
		return core.Conflict("OPERATION_NOT_CANCELLABLE", "operation does not support cancellation")
	}
	_, dup, e := a.store.RequestCancel(ctx, p, v.RunID, hash([]byte(v.ID+"\x00"+key)))
	if e != nil {
		return e
	}
	replay(c, dup)
	a.runtime.Wake()
	v, e = a.operation(ctx, p, v.ID)
	if e == nil {
		writeJSON(c, 202, v)
	}
	return e
}

func (a *adminAPI) operation(ctx context.Context, p core.Principal, id string) (core.Operation, error) {
	v, e := a.store.GetOperation(ctx, p.TenantID, id)
	if e == nil && !p.Allows(v.AgentID, v.BindingID) {
		e = core.NotFound()
	}
	return v, e
}

func (a *adminAPI) getArtifact(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.store.GetArtifact(ctx, p.TenantID, c.Param("artifact_id"))
	if e != nil {
		return e
	}
	if !p.Allows(v.AgentID, v.BindingID) {
		return core.NotFound()
	}
	writeJSON(c, 200, AdminArtifactView(v))
	return nil
}

func (a *adminAPI) listArtifacts(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	o.RunID = c.Query("run_id")
	o.MediaType = c.Query("media_type")
	if o.ConversationID != "" {
		if _, e = a.conversation(ctx, p, o.ConversationID); e != nil {
			return e
		}
	}
	if o.RunID != "" {
		if _, e = a.run(ctx, p, o.RunID); e != nil {
			return e
		}
	}
	v, e := a.store.ListArtifacts(ctx, p.TenantID, o)
	if e == nil {
		writeJSON(c, 200, mapPage(v, func(a core.Artifact) AdminArtifactView { return AdminArtifactView(a) }))
	}
	return e
}

func (a *adminAPI) artifactContent(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.store.GetArtifact(ctx, p.TenantID, c.Param("artifact_id"))
	if e != nil {
		return e
	}
	if !p.Allows(v.AgentID, v.BindingID) {
		return core.NotFound()
	}
	return a.download(ctx, c, v.ID, v.Size, v.SHA256, v.MediaType, v.Filename)
}

func (a *adminAPI) getInput(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	file, e := a.control.Store.GetInputFile(ctx, p, c.Param("file_id"), tenantFileAccess(c, p))
	if e != nil {
		return e
	}
	if !etag(c, file) {
		writeJSON(c, 200, AdminFileView(file))
	}
	return nil
}

func (a *adminAPI) listInputs(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	o, e := listOptions(c, p)
	if e != nil {
		return e
	}
	files, e := a.control.Store.ListInputFiles(ctx, p, o, tenantFileAccess(c, p))
	if e != nil {
		return e
	}
	writeJSON(c, 200, mapPage(files, func(f core.InputFile) AdminFileView { return AdminFileView(f) }))
	return nil
}

func (a *adminAPI) inputContent(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	file, e := a.control.Store.GetInputFile(ctx, p, c.Param("file_id"), tenantFileAccess(c, p))
	if e != nil {
		return e
	}
	if file.State != "ready" {
		return core.Conflict("FILE_NOT_READY", "upload has not finished; retry the original upload")
	}
	return a.download(ctx, c, file.ContentID, file.Size, file.SHA256, file.MediaType, file.Filename)
}

func (a *adminAPI) toolInvocations(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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

func (a *adminAPI) toolInvocation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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

func (a *adminAPI) scopedTool(ctx context.Context, p core.Principal, id string) (core.ToolInvocation, core.Run, error) {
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
