package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/sse"
	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

func cursor(id string, n int64) string { return id + ":" + strconv.FormatInt(n, 10) }
func parseCursor(expected, value string) (string, int64, error) {
	id, s, ok := strings.Cut(value, ":")
	n, e := strconv.ParseInt(s, 10, 64)
	if !ok || e != nil || n < 0 || id != expected {
		return "", 0, domain.ErrInvalid
	}
	return id, n, nil
}
func (a *API) stream(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	id := c.Param("id")
	conv, e := a.Store.GetConversation(ctx, p, id)
	if e != nil {
		return e
	}
	raw := string(c.GetHeader("Last-Event-ID"))
	if raw == "" {
		raw = c.Query("after_event_id")
	}
	n := conv.EventSeq
	if raw != "" {
		_, seq, e := parseCursor(id, raw)
		if e != nil || seq > n {
			return domain.ErrInvalid
		}
		n = seq
	}
	var live <-chan domain.Event
	if a.Bus != nil {
		var release func()
		live, release = a.Bus.Subscribe(p.Tenant, id)
		defer release()
	}
	c.Response.Header.Set("Cache-Control", "no-cache, no-store")
	c.Response.Header.Set("X-Accel-Buffering", "no")
	w := sse.NewWriter(c)
	send := func(key, kind string, data any) error {
		raw, e := json.Marshal(data)
		if e != nil {
			return e
		}
		if conn := c.GetConn(); conn != nil {
			if e = conn.SetWriteTimeout(10 * time.Second); e != nil {
				return e
			}
		}
		return w.WriteEvent(key, kind, raw)
	}
	if send("", "stream.ready", map[string]any{"conversation_id": id, "event_cursor": cursor(id, n)}) != nil {
		return nil
	}
	verify := func() error {
		if strings.HasPrefix(p.App, "debug:") {
			if _, ok := a.auth.get(c); !ok {
				return domain.ErrUnauthorized
			}
			return nil
		}
		current, e := a.principal(ctx, c)
		if e != nil {
			return e
		}
		if current != p {
			return domain.ErrUnauthorized
		}
		return nil
	}
	finished := make(map[string]bool)
	flush := func() error {
		for {
			list, e := a.Store.Events(ctx, p, id, n, 100)
			if e != nil {
				return e
			}
			if e = verify(); e != nil {
				return e
			}
			for _, event := range list {
				if event.Type == "run.status_changed" {
					b, _ := json.Marshal(event.Data)
					var status struct {
						Status string `json:"status"`
					}
					_ = json.Unmarshal(b, &status)
					if domain.Terminal(status.Status) || status.Status == "needs_attention" {
						finished[event.RunID] = true
					} else if status.Status == "running" {
						delete(finished, event.RunID)
					}
				}
				if e = send(cursor(id, event.Seq), event.Type, event); e != nil {
					return e
				}
				n = event.Seq
			}
			if len(list) < 100 {
				return nil
			}
		}
	}
	if flush() != nil {
		return nil
	}
	tick := time.NewTicker(180 * time.Millisecond)
	defer tick.Stop()
	heartbeat := time.NewTicker(12 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if e = flush(); e != nil {
				if !errors.Is(e, context.Canceled) {
					code := "RECONNECT_REQUIRED"
					if errors.Is(e, domain.ErrUnauthorized) {
						code = "UNAUTHORIZED"
					}
					_ = send("", "stream.error", map[string]string{"code": code})
				}
				return nil
			}
		case v := <-live:
			if finished[v.RunID] {
				continue
			}
			if verify() != nil || send("", v.Type, v) != nil {
				return nil
			}
		case <-heartbeat.C:
			if send("", "stream.heartbeat", map[string]any{"event_cursor": cursor(id, n)}) != nil {
				return nil
			}
		}
	}
}
