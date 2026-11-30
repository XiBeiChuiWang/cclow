package httpapi

import (
	"bytes"
	"context"
	"io"
	"mime"
	"mime/multipart"

	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

func (a *adminAPI) registerSkillImports(h *server.Hertz) {
	root := "/admin/v1/tenants/:tenant_id"
	h.POST(root+"/skill-imports", a.wrap(a.createSkillImport))
	h.POST(root+"/skill-imports/:job_id/skills", a.wrap(a.applySkillImport))
	h.POST(root+"/skills/:resource_id/restorations", a.wrap(a.restoreSkill))
	h.POST("/admin/v1/skill-imports", a.wrap(a.createSkillImport))
	h.POST("/admin/v1/skill-imports/:job_id/skills", a.wrap(a.applySkillImport))
}
func (a *adminAPI) createSkillImport(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	media, params, e := mime.ParseMediaType(string(c.Request.Header.ContentType()))
	if e != nil {
		return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "JSON or multipart Skill upload required", HTTPStatus: 415}
	}
	var job core.ManagementJob
	var dup bool
	switch media {
	case "application/json":
		var in skills.GitHubImportRequest
		if e = body(c, &in); e != nil {
			return e
		}
		job, dup, e = a.control.CreateSkillGitHubImport(ctx, p, in, key)
	case "multipart/form-data":
		if params["boundary"] == "" {
			return core.Invalid("INVALID_MULTIPART", "multipart boundary required")
		}
		if len(c.Request.Body()) > skills.MaxUploadBytes+(64<<10) {
			return &core.Error{Code: "SKILL_UPLOAD_TOO_LARGE", Message: "Skill upload exceeds 20 MiB", HTTPStatus: 413}
		}
		reader := multipart.NewReader(bytes.NewReader(c.Request.Body()), params["boundary"])
		part, readErr := reader.NextPart()
		if readErr != nil || part.FormName() != "file" || part.FileName() == "" {
			return core.Invalid("INVALID_MULTIPART", "exactly one named file field is required")
		}
		filename := part.FileName()
		data, readErr := io.ReadAll(io.LimitReader(part, skills.MaxUploadBytes+1))
		part.Close()
		if readErr != nil {
			return core.Invalid("INVALID_MULTIPART", "Skill upload could not be read")
		}
		if len(data) > skills.MaxUploadBytes {
			return &core.Error{Code: "SKILL_UPLOAD_TOO_LARGE", Message: "Skill upload exceeds 20 MiB", HTTPStatus: 413}
		}
		if _, readErr = reader.NextPart(); readErr != io.EOF {
			return core.Invalid("INVALID_MULTIPART", "exactly one file field is required")
		}
		job, dup, e = a.control.CreateSkillUploadImport(ctx, p, filename, data, key)
	default:
		return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "JSON or multipart Skill upload required", HTTPStatus: 415}
	}
	if e != nil {
		return e
	}
	replay(c, dup)
	managementAccepted(c, job)
	return nil
}
func (a *adminAPI) skillImportResource(ctx context.Context, c *app.RequestContext, r core.ControlResource, dup bool, status int) error {
	var view map[string]any
	location := "/admin/v1/skills/" + r.ID
	if r.Scope == core.ScopePlatform {
		view = resourceView(r)
	} else {
		var e error
		view, e = a.managedResourceView(ctx, r)
		if e != nil {
			return e
		}
		location = "/admin/v1/tenants/" + r.TenantID + "/skills/" + r.ID
	}
	replay(c, dup)
	c.Response.Header.Set("ETag", control.ETag(r))
	c.Response.Header.Set("Location", location)
	writeJSON(c, status, view)
	return nil
}
func (a *adminAPI) applySkillImport(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in control.SkillApplyRequest
	if e = body(c, &in); e != nil {
		return e
	}
	r, dup, e := a.control.ApplySkillImport(ctx, p, c.Param("job_id"), in, key)
	if e != nil {
		return e
	}
	status := 200
	if r.Version == 1 {
		status = 201
	}
	return a.skillImportResource(ctx, c, r, dup, status)
}
func (a *adminAPI) restoreSkill(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var in control.SkillRestoreRequest
	if e = body(c, &in); e != nil {
		return e
	}
	r, dup, e := a.control.RestoreSkill(ctx, p, c.Param("resource_id"), in, key)
	if e != nil {
		return e
	}
	return a.skillImportResource(ctx, c, r, dup, 200)
}
