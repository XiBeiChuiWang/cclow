package httpapi

import (
	"bytes"
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
)

func (a *api) registerFiles(h *server.Hertz) {
	h.POST("/v1/files", a.wrap(a.uploadInput))
	h.GET("/v1/files", a.wrap(a.listInputs))
	h.GET("/v1/files/:file_id", a.wrap(a.getInput))
	h.GET("/v1/files/:file_id/content", a.wrap(a.inputContent))
	h.DELETE("/v1/files/:file_id", a.wrap(a.deleteInput))
}
func tenantFileAccess(c *app.RequestContext, p core.Principal) bool {
	purpose, _ := c.Get("credential_purpose")
	return purpose == core.PurposeTenantConfig && p.AllowedAgentIDs == nil && p.AllowedBindingIDs == nil
}
func (a *api) uploadInput(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	if a.artifacts == nil {
		return &core.Error{Code: "FILE_STORAGE_UNAVAILABLE", Message: "file storage is unavailable", HTTPStatus: 503}
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	media, params, e := mime.ParseMediaType(string(c.Request.Header.ContentType()))
	if e != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "multipart/form-data with one file field is required", HTTPStatus: 415}
	}
	reader := multipart.NewReader(bytes.NewReader(c.Request.Body()), params["boundary"])
	var content []byte
	name, binding, agent := "", "", ""
	seen := map[string]bool{}
	for count := 0; ; count++ {
		part, e := reader.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil || count >= 3 {
			return core.Invalid("INVALID_MULTIPART", "one file and optional binding_id/agent_id fields are supported")
		}
		field := part.FormName()
		if seen[field] {
			part.Close()
			return core.Invalid("INVALID_MULTIPART", "duplicate multipart field")
		}
		seen[field] = true
		switch field {
		case "file":
			name = part.FileName()
			content, e = io.ReadAll(io.LimitReader(part, artifact.MaxBytes+1))
			if e != nil {
				part.Close()
				return e
			}
			if len(content) > artifact.MaxBytes {
				part.Close()
				return &core.Error{Code: "FILE_TOO_LARGE", Message: "input exceeds 20 MiB", HTTPStatus: 413}
			}
		case "binding_id", "agent_id":
			raw, e := io.ReadAll(io.LimitReader(part, 257))
			if e != nil || len(raw) > 256 {
				part.Close()
				return core.Invalid("INVALID_MULTIPART", "binding or Agent ID is invalid")
			}
			if field == "binding_id" {
				binding = string(raw)
			} else {
				agent = string(raw)
			}
		default:
			part.Close()
			return core.Invalid("INVALID_MULTIPART", "unexpected multipart field")
		}
		part.Close()
	}
	if !seen["file"] || name == "" {
		return core.Invalid("FILE_REQUIRED", "one named file is required")
	}
	if binding != "" {
		cfg, e := a.cfg.Resolve(p.TenantID, binding, agent)
		if e != nil {
			return e
		}
		if !p.Allows(cfg.AgentID, cfg.BindingID) {
			return core.NotFound()
		}
		agent = cfg.AgentID
	} else if agent != "" {
		return core.Invalid("BINDING_REQUIRED", "agent_id requires binding_id")
	}
	id := "file_" + hash([]byte(p.TenantID + "\x00" + p.SubjectType + "\x00" + p.SubjectID + "\x00" + key))[:32]

	file, replayed, e := a.control.Store.ReserveInputFile(ctx, p, core.InputFile{ID: id, Filename: artifact.CleanFilename(name), MediaType: http.DetectContentType(content), Size: int64(len(content)), SHA256: hash(content), BindingID: binding, AgentID: agent}, key)
	if e != nil {
		return e
	}
	c.Response.Header.Set("Location", "/v1/files/"+file.ID)
	if file.State != "ready" {
		file, e = a.control.Store.FinishInputUpload(ctx, p, file.ID, key, func(call context.Context) (core.Artifact, error) {
			return a.artifacts.Put(call, core.Artifact{TenantID: p.TenantID, ConversationID: "input-files", RunID: id, InvocationID: id, Kind: "input", Filename: name}, bytes.NewReader(content))
		})
		if e != nil {
			return e
		}
	}

	replay(c, replayed)
	c.Response.Header.Set("Location", "/v1/files/"+file.ID)
	writeJSON(c, 201, file)
	return nil
}
func (a *api) getInput(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	file, e := a.control.Store.GetInputFile(ctx, p, c.Param("file_id"), tenantFileAccess(c, p))
	if e != nil {
		return e
	}
	if !etag(c, file) {
		writeJSON(c, 200, file)
	}
	return nil
}
func (a *api) listInputs(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
	writeJSON(c, 200, files)
	return nil
}
func (a *api) deleteInput(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if e = a.control.Store.DeleteInputFile(ctx, p, c.Param("file_id"), key, tenantFileAccess(c, p)); e != nil {
		return e
	}
	c.SetStatusCode(204)
	return nil
}
func (a *api) inputContent(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
