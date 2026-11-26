package httpapi

import (
	"context"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"io"
	"mime"
	"strconv"
	"strings"
)

func (a *runtimeAPI) getArtifact(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.store.GetArtifact(ctx, p.TenantID, c.Param("artifact_id"))
	if e != nil {
		return e
	}
	if _, e = a.conversation(ctx, p, v.ConversationID); e != nil {
		return e
	}
	writeJSON(c, 200, RuntimeArtifactView(v))
	return nil
}
func (a *runtimeAPI) listArtifacts(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
		writeJSON(c, 200, mapPage(v, func(a core.Artifact) RuntimeArtifactView { return RuntimeArtifactView(a) }))
	}
	return e
}

type limitedBody struct {
	io.Reader
	io.Closer
}

func (a *runtimeAPI) artifactContent(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	v, e := a.store.GetArtifact(ctx, p.TenantID, c.Param("artifact_id"))
	if e != nil {
		return e
	}
	if _, e = a.conversation(ctx, p, v.ConversationID); e != nil {
		return e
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
func parseRange(value string, size int64) (start, end int64, err error) {
	invalid := func() (int64, int64, error) {
		return 0, 0, &core.Error{Code: "INVALID_RANGE", Message: "a satisfiable single byte range is required", HTTPStatus: 416}
	}
	if len(value) > 128 || !strings.HasPrefix(value, "bytes=") || strings.Contains(value, ",") || size == 0 {
		return invalid()
	}
	left, right, ok := strings.Cut(strings.TrimPrefix(value, "bytes="), "-")
	if !ok {
		return invalid()
	}
	end = size - 1
	if left == "" {
		n, e := strconv.ParseInt(right, 10, 64)
		if e != nil || n <= 0 {
			return invalid()
		}
		start = max(0, size-n)
	} else {
		start, e := strconv.ParseInt(left, 10, 64)
		if e != nil || start < 0 || start >= size {
			return invalid()
		}
		if right != "" {
			end, e = strconv.ParseInt(right, 10, 64)
			if e != nil || end < start {
				return invalid()
			}
			end = min(end, size-1)
		}
		return start, end, nil
	}
	return start, end, nil
}
