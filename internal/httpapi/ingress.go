package httpapi

import (
	"context"
	"github.com/cloudwego/hertz/pkg/app"
	"net/http"
)

func (a *ingressAPI) webhookIngress(ctx context.Context, c *app.RequestContext) {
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

func (a *ingressAPI) feishuIngress(ctx context.Context, c *app.RequestContext) {
	headers := http.Header{}
	for _, name := range []string{"X-Lark-Request-Timestamp", "X-Lark-Request-Nonce", "X-Lark-Signature"} {
		headers.Set(name, string(c.Request.Header.Peek(name)))
	}
	result, e := a.channels.Feishu(ctx, c.Param("binding_id"), headers, c.Request.Body())
	if e != nil {
		problem(c, e)
		return
	}
	if result.Challenge != "" {
		writeJSON(c, 200, map[string]string{"challenge": result.Challenge})
		return
	}
	if result.Run != nil {
		a.runtime.Wake()
	}
	writeJSON(c, 200, map[string]int{"code": 0})
}
