package httpapi

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/sse"
	"strconv"
	"time"
)

func eventCursor(c *app.RequestContext) (int64, error) {
	q, h := c.Query("after_event_id"), string(c.Request.Header.Peek("Last-Event-ID"))
	if q != "" && h != "" && q != h {
		return 0, core.Invalid("INVALID_EVENT_CURSOR", "query cursor and Last-Event-ID disagree")
	}
	if q == "" {
		q = h
	}
	return core.ParseEventID(c.Param("conversation_id"), q)
}
func (a *runtimeAPI) events(ctx context.Context, c *app.RequestContext, p core.Principal) error {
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
func (a *runtimeAPI) stream(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	id := c.Param("conversation_id")
	if _, e := a.conversation(ctx, p, id); e != nil {
		return e
	}
	after, e := eventCursor(c)
	if e != nil {
		return e
	}
	return a.streamConversation(ctx, c, p, after, func() error {
		current, purpose, e := a.credential(ctx, c)
		if e != nil {
			return e
		}
		if purpose != core.PurposeAppRuntime || current.SubjectType != "application" || current.SubjectKey() != p.SubjectKey() || current.TenantID != p.TenantID {
			return core.Unauthorized()
		}
		current.Access = core.ResourceAccess{}
		_, e = a.conversation(ctx, current, id)
		return e
	})
}

func (a *dependencies) streamConversation(ctx context.Context, c *app.RequestContext, p core.Principal, after int64, reauthorize func() error) error {
	id := c.Param("conversation_id")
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
			if delta.Type == "reasoning_summary.delta" && !p.IsAdmin() {
				continue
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
			if e = reauthorize(); e != nil {
				_ = write("", "stream.error", map[string]string{"code": "AUTHENTICATION_EXPIRED"})
				return nil
			}
			if c.GetConn().SetWriteTimeout(10*time.Second) != nil || w.WriteKeepAlive() != nil {
				return nil
			}
		}
	}
}

// A replayed committed message supersedes buffered speculative text.
type deltaGate struct {
	messages map[string]bool
	runs     map[string]bool
}

func (g *deltaGate) observe(ev core.Event) {
	if g.messages == nil {
		g.messages = map[string]bool{}
		g.runs = map[string]bool{}
	}
	if ev.Type == "message.committed" {
		var m core.Message
		if json.Unmarshal(ev.Data, &m) == nil {
			g.messages[m.ID] = true
		}
	}
	switch ev.Type {
	case "run.completed", "run.failed", "run.canceled", "run.needs_attention":
		g.runs[ev.RunID] = true
	}
}
func (g *deltaGate) allow(d core.Delta) bool { return !g.messages[d.MessageID] && !g.runs[d.RunID] }
