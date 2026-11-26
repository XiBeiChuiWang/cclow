package httpapi_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/httpapi"
	"github.com/cloudwego/hertz/pkg/common/ut"
)

// This adapter stands in for a trusted JWT verifier. The caller never supplies
// user_id in business JSON; one application identity serves separate users.
type userAcceptanceIdentity struct{ current atomic.Value }

func (r *userAcceptanceIdentity) Resolve(context.Context, string) (core.Principal, error) {
	user := r.current.Load().(string)
	return core.Principal{TenantID: "a", SubjectType: "application", SubjectID: "web-bff", UserID: &user}, nil
}
func TestRuntimeHTTPTrustedUsersCannotShareContextOrCache(t *testing.T) {
	f := setup(t, provider(answer))
	resolver := &userAcceptanceIdentity{}
	resolver.current.Store("alice")
	h := httpapi.NewWithArtifacts(f.store, f.runtime, resolver, f.cfg, f.files)
	defer h.Engine.Close()
	request := func(method, path, payload string) (int, []byte) {
		t.Helper()
		var body *ut.Body
		if payload != "" {
			body = &ut.Body{Body: strings.NewReader(payload), Len: len(payload)}
		}
		res := ut.PerformRequest(h.Engine, method, path, body, ut.Header{Key: "Authorization", Value: "Bearer same-application-token"}, ut.Header{Key: "Content-Type", Value: "application/json"}, ut.Header{Key: "Idempotency-Key", Value: "same-request"})
		return res.Code, res.Body.Bytes()
	}
	create := func() core.Conversation {
		t.Helper()
		code, body := request("POST", "/v1/conversations", `{"binding_id":"binding","external_context_key":"same-external-chat","metadata":{"user_id":"spoofed"}}`)
		if code != 201 && code != 200 {
			t.Fatalf("create: %d %s", code, body)
		}
		return decode[core.Conversation](t, body)
	}
	alice := create()
	resolver.current.Store("bob")
	bob := create()
	if alice.ID == bob.ID {
		t.Fatal("two trusted users received the same external context/cache")
	}
	if code, body := request("GET", "/v1/conversations/"+alice.ID, ""); code != 404 {
		t.Fatalf("cross-user detail: %d %s", code, body)
	}
	code, body := request("GET", "/v1/conversations", "")
	if code != 200 {
		t.Fatal(code, string(body))
	}
	page := decode[core.Page[core.Conversation]](t, body)
	if len(page.Items) != 1 || page.Items[0].ID != bob.ID {
		t.Fatal("list crossed user boundary", string(body))
	}
	resolver.current.Store("alice")
	if again := create(); again.ID != alice.ID {
		t.Fatal("owner's idempotent replay changed")
	}
	stored, err := f.store.GetConversation(context.Background(), "a", alice.ID)
	if err != nil || stored.Access.Owner != "alice" {
		raw, _ := json.Marshal(stored)
		t.Fatal("JSON changed trusted owner", string(raw), err)
	}
}
