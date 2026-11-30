package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/adminassistant"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/model"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/sse"
)

func (a *adminAPI) assistantTurn(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if err := a.management(); err != nil {
		return err
	}
	key, err := commandKey(c)
	if err != nil {
		return err
	}
	if len(c.Request.Body()) > 320<<10 {
		return core.Invalid("INVALID_ASSISTANT_TURN", "assistant turn request is too large")
	}
	var in adminassistant.Request
	if err := body(c, &in); err != nil {
		return err
	}
	assistant := adminassistant.New(a.control, model.New(nil).WithSecrets(a.control.Secrets))
	selected, err := assistant.Prepare(ctx, p, in)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(in)
	hash := sha256.Sum256(raw)
	if err := a.control.Store.ReserveAssistantTurn(ctx, p, key, hash[:]); err != nil {
		return err
	}
	c.Response.Header.Set("X-Accel-Buffering", "no")
	w := sse.NewWriter(c)
	c.Response.Header.Set("Cache-Control", "no-store")
	write := func(kind string, value any) error {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if err := c.GetConn().SetWriteTimeout(10 * time.Second); err != nil {
			return err
		}
		return w.WriteEvent("", kind, raw)
	}
	if write("assistant.ready", map[string]string{"model_id": selected.ID}) != nil {
		return nil
	}
	call, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	type event struct {
		kind  string
		value any
	}
	events := make(chan event, 8)
	emit := func(kind string, value any) {
		select {
		case events <- event{kind, value}:
		case <-call.Done():
		}
	}
	go func() {
		defer close(events)
		if err := assistant.Run(call, p, selected, in, key, emit); err != nil {
			problem := core.AsError(err)
			emit("assistant.error", map[string]string{"code": problem.Code, "message": problem.Message})
			return
		}
		emit("assistant.done", struct{}{})
	}()
	keepalive := time.NewTicker(5 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-call.Done():
			if errors.Is(call.Err(), context.DeadlineExceeded) {
				_ = write("assistant.error", map[string]string{"code": "ASSISTANT_TURN_TIMEOUT", "message": "本轮助手请求已结束。已提交的安装和导入任务可在后台继续查看。"})
			}
			return nil
		case item, ok := <-events:
			if !ok || write(item.kind, item.value) != nil {
				return nil
			}
		case <-keepalive.C:
			if c.GetConn().SetWriteTimeout(10*time.Second) != nil || w.WriteKeepAlive() != nil {
				return nil
			}
		}
	}
}
