package feishu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestProcessingReactionIsDeletedBeforeFinalReply(t *testing.T) {
	ctx := context.Background()
	store := newReactionFixture()
	store.pending = []application.Delivery{store.delivery("processing_reaction")}
	var calls []string
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			w.Write([]byte(`{"code":0,"tenant_access_token":"tenant-token","expire":3600}`))
		case "/open-apis/im/v1/messages/om_source/reactions":
			var body struct {
				Reaction struct {
					Emoji string `json:"emoji_type"`
				} `json:"reaction_type"`
			}
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&body) != nil || body.Reaction.Emoji != "OnIt" {
				t.Errorf("invalid reaction request %s %+v", r.Method, body)
			}
			calls = append(calls, "add")
			w.Write([]byte(`{"code":0,"data":{"reaction_id":"reaction_id_1"}}`))
		case "/open-apis/im/v1/messages/om_source/reactions/reaction_id_1":
			if r.Method != http.MethodDelete {
				t.Errorf("unexpected reaction method %s", r.Method)
			}
			calls = append(calls, "delete")
			w.Write([]byte(`{"code":0}`))
		case "/open-apis/im/v1/messages/om_source/reply":
			if !store.cleared {
				t.Error("reply sent before durable removal evidence")
			}
			calls = append(calls, "reply")
			w.Write([]byte(`{"code":0,"data":{"message_id":"om_reply"}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	m := New(store, fixtureCredentials{}, nil)
	m.apiBase = server.URL
	m.deliveryBatch(ctx)
	if store.reactionID != "reaction_id_1" || store.reactionState != "sent" {
		t.Fatalf("reaction result: %q %q", store.reactionID, store.reactionState)
	}
	store.pending = []application.Delivery{store.delivery("final")}
	m = New(store, fixtureCredentials{}, nil)
	m.apiBase = server.URL
	m.deliveryBatch(ctx)
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 3 || calls[0] != "add" || calls[1] != "delete" || calls[2] != "reply" || store.finalState != "sent" {
		t.Fatalf("delivery order %v state %q", calls, store.finalState)
	}
}

func TestUnknownReactionNeverMakesFinalReplyFromEmptyLookup(t *testing.T) {
	ctx := context.Background()
	store := newReactionFixture()
	store.pending = []application.Delivery{store.delivery("final")}
	store.reactionState = "unknown"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			w.Write([]byte(`{"code":0,"tenant_access_token":"tenant-token","expire":3600}`))
		case "/open-apis/im/v1/messages/om_source/reactions":
			if r.Method != http.MethodGet || r.URL.Query().Get("reaction_type") != "OnIt" {
				t.Errorf("unexpected reconciliation request %s %s", r.Method, r.URL.String())
			}
			w.Write([]byte(`{"code":0,"data":{"items":[],"has_more":false}}`))
		default:
			t.Errorf("unexpected request while reaction was unknown: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	m := New(store, fixtureCredentials{}, nil)
	m.apiBase = server.URL
	m.deliveryBatch(ctx)
	if store.cleared || store.finalState != "retry" {
		t.Fatalf("uncertain final delivery state %q cleared=%v", store.finalState, store.cleared)
	}
}

type reactionFixture struct {
	fixtureStore
	pending                               []application.Delivery
	reactionID, reactionState, finalState string
	cleared                               bool
}

func newReactionFixture() *reactionFixture {
	return &reactionFixture{fixtureStore: fixtureStore{bindings: []domain.Resource{botResource("bot", "cli_original")}}}
}

func (f *reactionFixture) delivery(kind string) application.Delivery {
	return application.Delivery{ID: kind, Tenant: "project", BindingID: "bot", MessageID: "om_source", Kind: kind, Text: "answer"}
}

func (f *reactionFixture) Deliveries(context.Context, int) ([]application.Delivery, error) {
	return f.pending, nil
}

func (f *reactionFixture) CompleteDelivery(_ context.Context, _ string, _ int, state, _ string) error {
	f.finalState = state
	return nil
}

func (f *reactionFixture) AuthorizeProcessingReaction(context.Context, string, int) error {
	return nil
}

func (f *reactionFixture) AuthorizeFinalReply(context.Context, string, int) error {
	return nil
}

func (f *reactionFixture) CompleteProcessingReaction(_ context.Context, _ string, _ int, state, _ string, id string) error {
	f.reactionID, f.reactionState = id, state
	return nil
}

func (f *reactionFixture) ProcessingReaction(context.Context, application.Delivery) (string, string, error) {
	if f.cleared {
		return "", "", nil
	}
	return f.reactionID, f.reactionState, nil
}

func (f *reactionFixture) RecordProcessingReaction(_ context.Context, _ string, _ int, id string) error {
	f.reactionID = id
	return nil
}

func (f *reactionFixture) ConfirmReactionRemoval(context.Context, string, int) error {
	f.cleared = true
	return nil
}

func TestUnknownReactionReconciliationDeletesOnlyThisAppReaction(t *testing.T) {
	ctx := context.Background()
	store := newReactionFixture()
	store.pending = []application.Delivery{store.delivery("final")}
	store.reactionState = "unknown"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			w.Write([]byte(`{"code":0,"tenant_access_token":"tenant-token","expire":3600}`))
		case "/open-apis/im/v1/messages/om_source/reactions":
			if r.Method != http.MethodGet {
				t.Errorf("unexpected reaction method %s", r.Method)
			}
			if r.URL.Query().Get("page_token") == "" {
				w.Write([]byte(`{"code":0,"data":{"items":[{"reaction_id":"human","operator":{"operator_type":"user","operator_id":"ou_user"},"reaction_type":{"emoji_type":"OnIt"}}],"has_more":true,"page_token":"next"}}`))
				return
			}
			w.Write([]byte(`{"code":0,"data":{"items":[{"reaction_id":"other_bot","operator":{"operator_type":"app","operator_id":"cli_other"},"reaction_type":{"emoji_type":"OnIt"}},{"reaction_id":"owned","operator":{"operator_type":"app","operator_id":"cli_original"},"reaction_type":{"emoji_type":"OnIt"}}],"has_more":false}}`))
		case "/open-apis/im/v1/messages/om_source/reactions/owned":
			if r.Method != http.MethodDelete || store.reactionID != "owned" {
				t.Errorf("attempted reaction deletion without recording recovered evidence")
			}
			w.Write([]byte(`{"code":0}`))
		case "/open-apis/im/v1/messages/om_source/reply":
			if !store.cleared {
				t.Error("replied before the reaction was confirmed cleared")
			}
			w.Write([]byte(`{"code":0,"data":{"message_id":"om_reply"}}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	m := New(store, fixtureCredentials{}, nil)
	m.apiBase = server.URL
	m.deliveryBatch(ctx)
	if store.finalState != "sent" || store.reactionID != "owned" || !store.cleared {
		t.Fatalf("unexpected reply or reaction state: %q %q %v", store.finalState, store.reactionID, store.cleared)
	}
}
