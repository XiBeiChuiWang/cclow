package httpapi

import (
	"context"
	"github.com/cloudwego/hertz/pkg/app"
	"net/http"
)

func (a *api) webhookIngress(ctx context.Context, c *app.RequestContext) {
	headers := http.Header{}
	for _, name := range []string{"X-Cclow-Event-Id", "X-Cclow-Timestamp", "X-Cclow-Key-Id", "X-Cclow-Signature"} {
		headers.Set(name, string(c.Request.Header.Peek(name)))
	}
	run, dup, e := a.channels.Webhook(ctx, c.Param("binding_id"), headers, c.Request.Body())
	if e != nil {
		problem(c, e)
		return
	}
	replay(c, dup)
	a.runtime.Wake()
	writeJSON(c, 202, run)
}
