package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestGroupCommandUsesTrustedMentionActorAndThread(t *testing.T) {
	raw := []byte(`{"schema":"2.0","header":{"app_id":"cli_bot","event_type":"im.message.receive_v1"},"event":{"sender":{"sender_type":"user","sender_id":{"open_id":"ou_operator"}},"message":{"message_id":"om_original","chat_id":"oc_group","chat_type":"group","thread_id":"omt_topic","message_type":"text","content":"{\"text\":\"@_user_1 /compact retain facts\"}","mentions":[{"key":"@_user_1","id":{"open_id":"ou_bot"}}]}}}`)
	resource := domain.Resource{Tenant: "project", ID: "binding", Version: 5}
	cfg := bindingConfig{AppID: "cli_bot", GroupMode: "mention", GroupOperators: []string{"ou_operator"}, EnabledCommands: []string{"/compact"}}
	in, accepted, err := decodeInbox(raw, resource, cfg, "ou_bot")
	if err != nil || !accepted {
		t.Fatalf("expected group command receipt: %+v %v", in, err)
	}
	var metadata inboxMetadata
	_ = json.Unmarshal([]byte(in.Payload), &metadata)
	if in.Tenant != "project" || in.Sender != "ou_operator" || in.MessageID != "om_original" || in.ChatID != "group:oc_group:thread:omt_topic" || in.Text != "retain facts" || metadata.Command != "/compact" || !metadata.Authorized || metadata.BindingVersion != 5 {
		t.Fatalf("wrong receipt %+v metadata %+v", in, metadata)
	}
	if _, accepted, err = decodeInbox(raw, resource, cfg, "ou_other"); err != nil || accepted {
		t.Fatalf("accepted a mention of a different user %v", err)
	}
	cfg.AppID = "cli_different"
	if _, _, err = decodeInbox(raw, resource, cfg, "ou_bot"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("accepted a different app %v", err)
	}
}

func TestReplyUsesStableTokenAndOriginalMessage(t *testing.T) {
	var uuids []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			if r.Method != http.MethodPost {
				t.Errorf("wrong token method %s", r.Method)
			}
			w.Write([]byte(`{"code":0,"tenant_access_token":"tenant-token","expire":3600}`))
		case "/open-apis/im/v1/messages/om_message/reply":
			if r.Header.Get("Authorization") != "Bearer tenant-token" {
				t.Errorf("missing tenant authorization")
			}
			var input struct {
				UUID    string `json:"uuid"`
				Thread  bool   `json:"reply_in_thread"`
				Type    string `json:"msg_type"`
				Content string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || !input.Thread || input.Type != "interactive" {
				t.Errorf("wrong reply %+v %v", input, err)
			}
			var content struct {
				Schema string
				Body   struct {
					Elements []struct{ Tag, Content string }
				}
			}
			if err := json.Unmarshal([]byte(input.Content), &content); err != nil || content.Schema != "2.0" ||
				len(content.Body.Elements) != 1 || content.Body.Elements[0].Tag != "markdown" ||
				content.Body.Elements[0].Content != "网页标题：**Example Domain**" {
				t.Errorf("reply did not contain a Markdown card: %s", input.Content)
			}
			uuids = append(uuids, input.UUID)
			if len(uuids) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Write([]byte(`{"code":0,"data":{"message_id":"om_reply"}}`))
		default:
			t.Errorf("unexpected provider path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()
	m := New(nil, nil, nil)
	m.apiBase = s.URL
	ctx := context.Background()
	delivery := application.Delivery{ID: "stable-delivery", MessageID: "om_message", Text: "网页标题：**Example Domain**"}
	state, detail := m.reply(ctx, bindingConfig{AppID: "cli_bot"}, "secret", delivery, true, nil)
	if state != "retry" {
		t.Fatalf("rate limited reply was %q %q", state, detail)
	}
	state, detail = m.reply(ctx, bindingConfig{AppID: "cli_bot"}, "secret", delivery, true, nil)
	if state != "sent" || len(uuids) != 2 || uuids[0] == "" || uuids[0] != uuids[1] || strings.Contains(detail, "secret") {
		t.Fatalf("reply %s %s %+v", state, detail, uuids)
	}
}

func TestSocketConfigurationKeepsProjectBindingsAndRejectsDuplicateApps(t *testing.T) {
	one := botResource("first", "cli_first")
	two := botResource("second", "cli_second")
	store := fixtureStore{bindings: []domain.Resource{one, two}}
	m := New(store, fixtureCredentials{}, nil)
	specs, invalid, err := m.socketSpecs(context.Background())
	if err != nil || len(specs) != 2 || len(invalid) != 0 {
		t.Fatalf("binding discovery %v %v %v", len(specs), invalid, err)
	}
	store.bindings = append(store.bindings, botResource("duplicate", "cli_first"))
	m.store = store
	specs, invalid, err = m.socketSpecs(context.Background())
	if err != nil || len(specs) != 1 || specs[scopeKey("project", "second")].cfg.AppID != "cli_second" || len(invalid) != 2 {
		t.Fatalf("duplicate binding detection %v %v %v", len(specs), invalid, err)
	}
}

func TestOutboxDoesNotPostUsingReplacementFeishuApp(t *testing.T) {
	store := fixtureStore{bindings: []domain.Resource{botResource("first", "cli_replacement")}}
	m := New(store, fixtureCredentials{}, nil)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("delivery attempted through a different application")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer s.Close()
	m.apiBase = s.URL
	state, _, _ := m.deliver(context.Background(), store, application.Delivery{Tenant: "project", BindingID: "first", MessageID: "om_old"}, 1)
	if state != "failed" {
		t.Fatalf("rotated app delivery marked %q", state)
	}
}

type fixtureStore struct {
	application.Store
	bindings []domain.Resource
}

func (f fixtureStore) ListResources(_ context.Context, tenant, kind string) ([]domain.Resource, error) {
	if tenant == "" && kind == "tenant" {
		return []domain.Resource{{ID: "project", Enabled: true}}, nil
	}
	if tenant == "project" && kind == "feishu" {
		return f.bindings, nil
	}
	return nil, domain.ErrNotFound
}

func (f fixtureStore) GetResource(_ context.Context, tenant, kind, id string, _ int64) (domain.Resource, error) {
	if tenant == "" && kind == "tenant" && id == "project" {
		return domain.Resource{ID: "project", Enabled: true}, nil
	}
	for _, resource := range f.bindings {
		if tenant == resource.Tenant && kind == resource.Kind && id == resource.ID {
			return resource, nil
		}
	}
	return domain.Resource{}, domain.ErrNotFound
}

func (f fixtureStore) DeliverySource(context.Context, string, string, string) (string, string, error) {
	return "p2p:oc_chat", `{"app_id":"cli_original","binding_version":1}`, nil
}

func (fixtureStore) BeginDelivery(context.Context, string) (int, error)                  { return 1, nil }
func (fixtureStore) CompleteDelivery(context.Context, string, int, string, string) error { return nil }

type fixtureCredentials struct{}

func (fixtureCredentials) Secret(context.Context, string, string) (string, error) {
	return "fixture", nil
}

func botResource(id, appID string) domain.Resource {
	cfg, _ := json.Marshal(bindingConfig{AppID: appID, Secret: "secret", AgentID: "agent"})
	return domain.Resource{ID: id, Tenant: "project", Kind: "feishu", Data: cfg, Enabled: true, Version: 2}
}
