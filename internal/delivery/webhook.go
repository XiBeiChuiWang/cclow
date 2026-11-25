package delivery

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
)

type Sender struct{ client *http.Client }

func NewSender(client *http.Client) *Sender {
	c := http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 32, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 10 * time.Second}}
	if client != nil {
		c = *client
	}
	c.Timeout = 15 * time.Second
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Sender{&c}
}
func Signature(timestamp, eventID string, raw []byte, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(timestamp + "." + eventID + "."))
	mac.Write(raw)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}
func RetryAfter(value string, at time.Time) time.Duration {
	if seconds, e := strconv.ParseInt(value, 10, 64); e == nil {
		if seconds < 0 {
			return 0
		}
		if seconds > 300 {
			return 300 * time.Second
		}
		return time.Duration(seconds) * time.Second
	}
	if t, e := http.ParseTime(value); e == nil {
		return min(max(t.Sub(at), 0), 300*time.Second)
	}
	return 0
}
func deliveryError(code, message string, retry bool) *core.Error {
	return &core.Error{Code: code, Message: message, HTTPStatus: 502, Stage: "delivery", Retryable: retry}
}
func (s *Sender) Send(ctx context.Context, claim core.DeliveryClaim) (core.DeliveryOutcome, error) {
	if claim.Target.Kind == "feishu" {
		return s.feishu(ctx, claim)
	}
	if claim.Target.Kind != "webhook" || claim.Target.Webhook == nil {
		return core.DeliveryOutcome{Status: "failed", Error: deliveryError("INVALID_DELIVERY_TARGET", "delivery channel is invalid", false)}, nil
	}
	target := claim.Target.Webhook
	key := os.Getenv(target.SigningKeyEnv)
	if key == "" {
		return core.DeliveryOutcome{Status: "blocked", Error: deliveryError("DELIVERY_CREDENTIAL_UNAVAILABLE", "delivery signing credential is unavailable", false)}, nil
	}
	req, e := http.NewRequestWithContext(ctx, "POST", target.URL, bytes.NewReader(claim.Payload))
	if e != nil {
		return core.DeliveryOutcome{Status: "failed", Error: deliveryError("INVALID_DELIVERY_TARGET", "delivery URL is invalid", false)}, nil
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Cclow-Event-Id", claim.EventID)
	req.Header.Set("X-Cclow-Timestamp", timestamp)
	req.Header.Set("X-Cclow-Key-Id", target.SigningKeyID)
	req.Header.Set("X-Cclow-Signature", Signature(timestamp, claim.EventID, claim.Payload, key))
	res, e := s.client.Do(req)
	if e != nil {
		return core.DeliveryOutcome{Status: "retry", Error: deliveryError("DELIVERY_TRANSPORT_ERROR", "receiver acceptance was not confirmed", true)}, nil
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	out := core.DeliveryOutcome{HTTPStatus: res.StatusCode}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		out.Status = "delivered"
		return out, nil
	}
	if res.StatusCode == 408 || res.StatusCode == 429 || res.StatusCode >= 500 {
		out.Status = "retry"
		out.RetryAfter = RetryAfter(res.Header.Get("Retry-After"), time.Now())
		out.Error = deliveryError("DELIVERY_RETRYABLE_RESPONSE", "receiver requested retry or is unavailable", true)
	} else {
		out.Status = "failed"
		out.Error = deliveryError("DELIVERY_REJECTED", "receiver rejected the outcome event", false)
	}
	return out, nil
}
func (s *Sender) feishu(context.Context, core.DeliveryClaim) (core.DeliveryOutcome, error) {
	return core.DeliveryOutcome{Status: "failed", Error: deliveryError("CHANNEL_UNAVAILABLE", "Feishu sender is not initialized", false)}, nil
}
