package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"io"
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
	return a.download(ctx, c, v.ID, v.Size, v.SHA256, v.MediaType, v.Filename)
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
