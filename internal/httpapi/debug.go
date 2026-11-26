package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/application"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
)

func (a *adminAPI) createDebugConversation(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in struct {
		AgentID  string                     `json:"agent_id"`
		Title    string                     `json:"title,omitempty"`
		Metadata map[string]json.RawMessage `json:"metadata,omitempty"`
	}
	if e = body(c, &in); e != nil {
		return e
	}
	v, dup, e := a.usecases.CreateDebugConversation(ctx, p, core.CreateConversation{AgentID: in.AgentID, Title: in.Title, Metadata: in.Metadata}, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	c.Response.Header.Set("Location", adminPath(p, "/conversations/"+v.ID))
	writeJSON(c, 201, AdminConversationView(v))
	return nil
}
func (a *adminAPI) submitDebug(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in struct {
		SourceRequestID string                     `json:"source_request_id"`
		Input           core.Input                 `json:"input"`
		Metadata        map[string]json.RawMessage `json:"metadata,omitempty"`
	}
	if e = body(c, &in); e != nil {
		return e
	}
	v, dup, e := a.usecases.SubmitDebug(ctx, p, c.Param("conversation_id"), core.CreateRun{SourceRequestID: in.SourceRequestID, Input: in.Input, Metadata: in.Metadata}, key)
	if e != nil {
		return e
	}
	replay(c, dup)
	c.Response.Header.Set("Location", adminPath(p, "/runs/"+v.ID))
	writeJSON(c, 202, AdminRunView(v))
	return nil
}
func (a *adminAPI) uploadDebug(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	if a.artifacts == nil {
		return &core.Error{Code: "FILE_STORAGE_UNAVAILABLE", Message: "file storage unavailable", HTTPStatus: 503}
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	media, params, e := mime.ParseMediaType(string(c.Request.Header.ContentType()))
	if e != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "multipart/form-data required", HTTPStatus: 415}
	}
	reader := multipart.NewReader(bytes.NewReader(c.Request.Body()), params["boundary"])
	var content []byte
	var name, conversation string
	seen := map[string]bool{}
	for {
		part, e := reader.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			return core.Invalid("INVALID_MULTIPART", "invalid multipart body")
		}
		field := part.FormName()
		if seen[field] || len(seen) >= 2 {
			part.Close()
			return core.Invalid("INVALID_MULTIPART", "one file and conversation_id required")
		}
		seen[field] = true
		switch field {
		case "file":
			name = part.FileName()
			content, e = io.ReadAll(io.LimitReader(part, artifact.MaxBytes+1))
		case "conversation_id":
			var raw []byte
			raw, e = io.ReadAll(io.LimitReader(part, 257))
			conversation = string(raw)
		default:
			part.Close()
			return core.Invalid("INVALID_MULTIPART", "unexpected multipart field")
		}
		part.Close()
		if e != nil {
			return e
		}
	}
	if name == "" || conversation == "" || len(conversation) > 256 {
		return core.Invalid("INVALID_MULTIPART", "named file and conversation_id required")
	}
	if len(content) > artifact.MaxBytes {
		return &core.Error{Code: "FILE_TOO_LARGE", Message: "input exceeds 20 MiB", HTTPStatus: 413}
	}
	conv, e := a.usecases.DebugConversation(ctx, p, conversation)
	if e != nil {
		return e
	}
	p = application.DebugPrincipal(p)
	id := "file_" + hash([]byte(p.TenantID + "\x00" + p.SubjectKey() + "\x00debug\x00" + key))[:32]
	f, dup, e := a.control.Store.ReserveInputFile(ctx, p, core.InputFile{ID: id, ConversationID: conv.ID, BindingID: "_debug", AgentID: conv.AgentID, Filename: artifact.CleanFilename(name), MediaType: http.DetectContentType(content), Size: int64(len(content)), SHA256: hash(content)}, key)
	if e != nil {
		return e
	}
	if f.State != "ready" {
		f, e = a.control.Store.FinishInputUpload(ctx, p, f.ID, key, func(call context.Context) (core.Artifact, error) {
			return a.artifacts.Put(call, core.Artifact{TenantID: p.TenantID, ConversationID: conv.ID, RunID: id, InvocationID: id, Kind: "input", Filename: name}, bytes.NewReader(content))
		})
		if e != nil {
			return e
		}
	}
	replay(c, dup)
	c.Response.Header.Set("Location", adminPath(p, "/files/"+f.ID))
	writeJSON(c, 201, AdminFileView(f))
	return nil
}
func (a *adminAPI) deleteDebugFile(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	f, e := a.control.Store.GetInputFile(ctx, p, c.Param("file_id"), true)
	if e != nil {
		return e
	}
	if f.Access.Purpose != "debug" || f.ConversationID == "" {
		return core.NotFound()
	}
	if _, e = a.usecases.DebugConversation(ctx, p, f.ConversationID); e != nil {
		return e
	}
	if e = a.control.Store.DeleteInputFile(ctx, application.DebugPrincipal(p), f.ID, key, true); e != nil {
		return e
	}
	c.SetStatusCode(204)
	return nil
}
