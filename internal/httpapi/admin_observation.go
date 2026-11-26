package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/sse"
	"io"
	"mime"
	"strconv"
	"time"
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
	// Subscribe before replay; durable reads below close every replay/live gap.
	deltas, unsubscribe := a.runtime.Subscribe(p.TenantID, id)
	defer unsubscribe()
	page, e := a.store.Events(ctx, p.TenantID, id, after, 100)
	if e != nil {
		return e
	}
	c.Response.Header.Set("X-Accel-Buffering", "no")
	w := sse.NewWriter(c)
	c.Response.Header.Set("Cache-Control", "no-store")
	write := func(eventID, kind string, v any) error {
		raw, _ := json.Marshal(v)
		if e := c.GetConn().SetWriteTimeout(10 * time.Second); e != nil {
			return e
		}
		return w.WriteEvent(eventID, kind, raw)
	}
	// Errors after headers are stream controls, never a second JSON response.
	if write("", "stream.ready", map[string]any{"conversation_id": id, "after_event_id": core.EventID(id, after)}) != nil {
		return nil
	}
	var gate deltaGate
	replay := func(v core.EventPage) error {
		for _, ev := range v.Items {
			if e := write(ev.ID, ev.Type, ev); e != nil {
				return e
			}
			gate.observe(ev)
			after, _ = strconv.ParseInt(ev.Seq, 10, 64)
		}
		return nil
	}
	if replay(page) != nil {
		return nil
	}
	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	for {
		if page.HasMore {
			page, e = a.store.Events(ctx, p.TenantID, id, after, 100)
			if e != nil {
				_ = write("", "stream.error", map[string]string{"code": "RECONNECT_REQUIRED"})
				return nil
			}
			if replay(page) != nil {
				return nil
			}
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case delta, ok := <-deltas:
			if !ok {
				_ = write("", "stream.error", map[string]string{"code": "RECONNECT_REQUIRED"})
				return nil
			}
			if !gate.allow(delta) {
				continue
			}
			if write("", delta.Type, delta) != nil {
				return nil
			}
		case <-poll.C:
			page, e = a.store.Events(ctx, p.TenantID, id, after, 100)
			if e != nil {
				_ = write("", "stream.error", map[string]string{"code": "RECONNECT_REQUIRED"})
				return nil
			}
			if replay(page) != nil {
				return nil
			}
		case <-heartbeat.C:
			if c.GetConn().SetWriteTimeout(10*time.Second) != nil || w.WriteKeepAlive() != nil {
				return nil
			}
		}
	}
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
	if a.artifacts == nil {
		return &core.Error{Code: "ARTIFACT_STORAGE_UNAVAILABLE", Message: "artifact storage is not available", HTTPStatus: 503}
	}
	tag := `"` + v.SHA256 + `"`
	c.Response.Header.Set("ETag", tag)
	if string(c.Request.Header.Peek("If-None-Match")) == tag {
		c.SetStatusCode(304)
		return nil
	}
	start, end := int64(0), v.Size-1
	status := 200
	rangeHeader := string(c.Request.Header.Peek("Range"))
	ifRange := string(c.Request.Header.Peek("If-Range"))
	if ifRange != "" && ifRange != tag {
		rangeHeader = ""
	}
	if rangeHeader != "" {
		start, end, e = parseRange(rangeHeader, v.Size)
		if e != nil {
			c.Response.Header.Set("Content-Range", fmt.Sprintf("bytes */%d", v.Size))
			return e
		}
		status = 206
		c.Response.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, v.Size))
	}
	file, e := a.artifacts.Open(ctx, v.ID)
	if e != nil {
		return &core.Error{Code: "ARTIFACT_STORAGE_UNAVAILABLE", Message: "artifact bytes are unavailable", HTTPStatus: 503}
	}
	if _, e = file.Seek(start, io.SeekStart); e != nil {
		file.Close()
		return e
	}
	length := end - start + 1
	c.Response.Header.Set("Accept-Ranges", "bytes")
	c.Response.Header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": v.Filename}))
	c.Response.Header.Set("X-Content-Type-Options", "nosniff")
	c.Response.Header.SetContentType(v.MediaType)
	c.SetStatusCode(status)
	c.Response.SetBodyStream(&limitedBody{io.LimitReader(file, length), file}, int(length))
	return nil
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
	if a.artifacts == nil {
		return &core.Error{Code: "FILE_STORAGE_UNAVAILABLE", Message: "file storage unavailable", HTTPStatus: 503}
	}
	stream, e := a.artifacts.Open(ctx, file.ContentID)
	if e != nil {
		return &core.Error{Code: "FILE_STORAGE_UNAVAILABLE", Message: "file bytes unavailable", HTTPStatus: 503}
	}
	c.Response.Header.SetContentType(file.MediaType)
	c.Response.Header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Filename}))
	c.Response.Header.Set("X-Content-Type-Options", "nosniff")
	c.Response.Header.Set("ETag", `"`+file.SHA256+`"`)
	c.SetStatusCode(200)
	c.Response.SetBodyStream(&limitedBody{io.LimitReader(stream, file.Size), stream}, int(file.Size))
	return nil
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
