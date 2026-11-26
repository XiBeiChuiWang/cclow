package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"io"
	"strconv"
	"strings"
)

func hash(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func safeToken(v string, max int) bool {
	if len(v) == 0 || len(v) > max {
		return false
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:", r)) {
			return false
		}
	}
	return true
}
func body(c *app.RequestContext, v any) error {
	if !strings.HasPrefix(strings.ToLower(string(c.Request.Header.ContentType())), "application/json") {
		return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "application/json required", HTTPStatus: 415}
	}
	if len(c.Request.Body()) > 1<<20 {
		return &core.Error{Code: "REQUEST_TOO_LARGE", Message: "JSON request exceeds 1 MiB", HTTPStatus: 413}
	}
	raw := bytes.TrimSpace(c.Request.Body())
	if len(raw) == 0 || raw[0] != '{' {
		return core.Invalid("INVALID_BODY", "JSON object required")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return core.Invalid("INVALID_BODY", "invalid JSON fields or values")
	}
	if d.Decode(new(any)) != io.EOF {
		return core.Invalid("INVALID_BODY", "exactly one JSON object required")
	}
	return nil
}
func commandKey(c *app.RequestContext) (string, error) {
	v := string(c.Request.Header.Peek("Idempotency-Key"))
	if !safeToken(v, 256) {
		return "", core.Invalid("INVALID_IDEMPOTENCY_KEY", "Idempotency-Key is required; use 1-256 letters, digits, dot, colon, underscore or hyphen")
	}
	return v, nil
}
func limit(c *app.RequestContext) (int, error) {
	v := c.Query("limit")
	if v == "" {
		return 20, nil
	}
	n, e := strconv.Atoi(v)
	if e != nil || n < 1 || n > 100 {
		return 0, core.Invalid("INVALID_LIMIT", "limit must be between 1 and 100")
	}
	return n, nil
}
func listOptions(c *app.RequestContext, p core.Principal) (core.ListOptions, error) {
	n, e := limit(c)
	return core.ListOptions{Principal: &p, Purpose: c.Query("purpose"), Limit: n, Cursor: c.Query("cursor"), ConversationID: c.Query("conversation_id"), Status: c.Query("status"), BindingID: c.Query("binding_id"), AgentID: c.Query("agent_id"), ExternalContextKey: c.Query("external_context_key"), AllowedAgentIDs: p.AllowedAgentIDs, AllowedBindingIDs: p.AllowedBindingIDs}, e
}
func metadata(v any) error {
	raw, _ := json.Marshal(v)
	if len(raw) > 16<<10 {
		return core.Invalid("METADATA_TOO_LARGE", "metadata exceeds 16 KiB")
	}
	return nil
}

type messageCursor struct {
	Tenant       string `json:"t"`
	Conversation string `json:"c"`
	After        int64  `json:"s"`
	Identity     string `json:"i"`
}

func parseMessageCursor(raw string, p core.Principal, conv string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	var v messageCursor
	if e != nil || json.Unmarshal(b, &v) != nil || v.Tenant != p.TenantID || v.Identity != messageCursorIdentity(p) || v.Conversation != conv || v.After < 1 {
		return 0, core.Invalid("INVALID_CURSOR", "cursor does not match this conversation")
	}
	return v.After, nil
}
func encodeMessageCursor(p core.Principal, conv string, after int64) string {
	raw, _ := json.Marshal(messageCursor{Tenant: p.TenantID, Conversation: conv, After: after, Identity: messageCursorIdentity(p)})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func messageCursorIdentity(p core.Principal) string {
	raw, _ := json.Marshal([]any{p.SubjectKey(), p.Scope()})
	return hash(raw)
}
