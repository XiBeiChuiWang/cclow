package httpapi

import (
	"context"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"io"
	"mime"
	"strings"
)

func matchesETag(header, tag string) bool {
	for _, v := range strings.Split(header, ",") {
		v = strings.TrimSpace(v)
		if v == "*" || strings.TrimPrefix(v, "W/") == strings.TrimPrefix(tag, "W/") {
			return true
		}
	}
	return false
}
func conditionalRead(c *app.RequestContext, tag string) bool {
	c.Response.Header.Set("ETag", tag)
	if matchesETag(string(c.Request.Header.Peek("If-None-Match")), tag) {
		c.SetStatusCode(304)
		return true
	}
	return false
}

// Call only after domain-specific authorization. Shared byte transport owns no
// resource policy and cannot accept a tenant, principal or unvalidated file ID.
func (a *dependencies) download(ctx context.Context, c *app.RequestContext, id string, size int64, sha, media, name string) error {
	tag := `"` + sha + `"`
	if conditionalRead(c, tag) {
		return nil
	}
	if a.artifacts == nil {
		return &core.Error{Code: "FILE_STORAGE_UNAVAILABLE", Message: "file storage unavailable", HTTPStatus: 503}
	}
	start, end, status := int64(0), size-1, 200
	value := string(c.Request.Header.Peek("Range"))
	if ifRange := string(c.Request.Header.Peek("If-Range")); ifRange != "" && ifRange != tag {
		value = ""
	}
	if value != "" {
		var e error
		start, end, e = parseRange(value, size)
		if e != nil {
			c.Response.Header.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			return e
		}
		status = 206
		c.Response.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
	}
	file, e := a.artifacts.Open(ctx, id)
	if e != nil {
		return &core.Error{Code: "FILE_STORAGE_UNAVAILABLE", Message: "file bytes unavailable", HTTPStatus: 503}
	}
	if _, e = file.Seek(start, io.SeekStart); e != nil {
		file.Close()
		return e
	}
	length := end - start + 1
	c.Response.Header.Set("Accept-Ranges", "bytes")
	c.Response.Header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	c.Response.Header.Set("X-Content-Type-Options", "nosniff")
	c.Response.Header.SetContentType(media)
	c.SetStatusCode(status)
	c.Response.SetBodyStream(&limitedBody{io.LimitReader(file, length), file}, int(length))
	return nil
}
