package httpapi

import (
	"context"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"net/url"
	"slices"
	"sort"
	"strings"
)

func (a *dependencies) cors(ctx context.Context, c *app.RequestContext) {
	origin := string(c.Request.Header.Peek("Origin"))
	if origin == "" {
		c.Next(ctx)
		return
	}
	c.Response.Header.Add("Vary", "Origin")
	if !sameOrigin(c, origin) && !slices.Contains(a.cfg.CORSOrigins, origin) {
		problem(c, core.Forbidden())
		c.Abort()
		return
	}
	c.Response.Header.Set("Access-Control-Allow-Origin", origin)
	c.Response.Header.Set("Access-Control-Expose-Headers", "ETag,Location,X-Request-ID,Retry-After,Idempotency-Replayed,Content-Range,Accept-Ranges,Content-Disposition")
	if string(c.Method()) == "OPTIONS" {
		method := string(c.Request.Header.Peek("Access-Control-Request-Method"))
		if !slices.Contains([]string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"}, method) {
			problem(c, core.Forbidden())
			c.Abort()
			return
		}
		headers := string(c.Request.Header.Peek("Access-Control-Request-Headers"))
		if len(headers) > 512 {
			problem(c, core.Forbidden())
			c.Abort()
			return
		}
		for _, h := range strings.Split(headers, ",") {
			if h != "" && !slices.Contains([]string{"authorization", "content-type", "idempotency-key", "if-match", "if-none-match", "last-event-id", "range", "if-range", "x-request-id", "ngrok-skip-browser-warning"}, strings.ToLower(strings.TrimSpace(h))) {
				problem(c, core.Forbidden())
				c.Abort()
				return
			}
		}
		c.Response.Header.Set("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
		c.Response.Header.Set("Access-Control-Allow-Headers", "Authorization,Content-Type,Idempotency-Key,If-Match,If-None-Match,Range,If-Range,Last-Event-ID,X-Request-ID,ngrok-skip-browser-warning")
		c.Response.Header.Set("Access-Control-Max-Age", "600")
		c.SetStatusCode(204)
		c.Abort()
		return
	}
	c.Next(ctx)
}

func sameOrigin(c *app.RequestContext, origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" &&
		strings.EqualFold(u.Host, string(c.Host())) && u.Scheme == string(c.Request.URI().Scheme())
}
func (a *adminAPI) metrics(ctx context.Context, c *app.RequestContext, _ core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	counts, e := a.control.Store.StatusCounts(ctx)
	if e != nil {
		return e
	}
	var out strings.Builder
	for _, table := range []string{"runs", "deliveries", "check_jobs"} {
		fmt.Fprintf(&out, "# TYPE cclow_%s gauge\n", table)
		statuses := []string{}
		for status := range counts[table] {
			statuses = append(statuses, status)
		}
		sort.Strings(statuses)
		if len(statuses) == 0 {
			fmt.Fprintf(&out, "cclow_%s{status=\"none\"} 0\n", table)
		}
		for _, status := range statuses {
			if !safeToken(status, 32) {
				continue
			}
			fmt.Fprintf(&out, "cclow_%s{status=%q} %d\n", table, status, counts[table][status])
		}
	}
	c.Response.Header.SetContentType("text/plain; version=0.0.4")
	c.Response.SetBodyString(out.String())
	return nil
}
