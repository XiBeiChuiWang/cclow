package channel

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"github.com/XiBeiChuiWang/cclow/internal/webhook"
	"io"
	"net/http"
	"time"
)

func (s *Service) Webhook(ctx context.Context, bindingID string, headers http.Header, raw []byte) (core.Run, bool, error) {
	tenant, binding, e := s.cfg.LookupIngress(bindingID, "webhook")
	if e != nil {
		return core.Run{}, false, e
	}
	ref := ""
	if binding.Webhook != nil {
		ref = binding.Webhook.Keys[headers.Get("X-Cclow-Key-Id")]
	}
	credential, secretErr := secret.Resolve(ctx, s.secrets, tenant.ID, "webhook", ref)
	if secretErr != nil || ref == "" || !webhook.VerifyIngress(bindingID, headers.Get("X-Cclow-Timestamp"), headers.Get("X-Cclow-Event-Id"), headers.Get("X-Cclow-Signature"), raw, credential.Value, time.Now()) {
		return core.Run{}, false, authError()
	}
	var envelope Envelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 1<<20 || decoder.Decode(&envelope) != nil || decoder.Decode(new(any)) != io.EOF {
		return core.Run{}, false, core.Invalid("INVALID_CHANNEL_INPUT", "invalid standard Webhook envelope")
	}
	if envelope.SourceRequestID != headers.Get("X-Cclow-Event-Id") {
		return core.Run{}, false, core.Invalid("EVENT_ID_MISMATCH", "event header and source_request_id must match")
	}
	return s.accept(ctx, tenant, binding, envelope, nil, "")
}
