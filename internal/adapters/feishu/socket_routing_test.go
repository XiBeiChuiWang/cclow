package feishu

import (
	"context"
	"encoding/json"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/application"
)

func TestFeishuRoutingEditsKeepLongConnection(t *testing.T) {
	ctx := context.Background()
	binding := botResource("ash", "cli_original")
	store := fixtureStore{}
	store.bindings = append(store.bindings, binding)
	m := New(store, fixtureCredentials{}, nil)
	before, _, err := m.socketSpecs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var cfg bindingConfig
	if err := json.Unmarshal(binding.Data, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.AgentID = "new-agent"
	cfg.EnabledCommands = []string{"/new"}
	cfg.GroupMode = "all"
	binding.Version++
	binding.Data, _ = json.Marshal(cfg)
	store.bindings[0] = binding
	m.store = store
	after, _, err := m.socketSpecs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	key := scopeKey(binding.Tenant, binding.ID)
	if before[key].fingerprint != after[key].fingerprint {
		t.Fatal("Agent and command edits must not reconnect the Feishu socket")
	}
	cfg.AppID = "cli_replacement"
	binding.Data, _ = json.Marshal(cfg)
	store.bindings[0] = binding
	m.store = store
	replaced, _, err := m.socketSpecs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if replaced[key].fingerprint == before[key].fingerprint {
		t.Fatal("a different Feishu application must replace the connection")
	}
}

type latestRoutingStore struct {
	fixtureStore
	received []application.Inbox
}

func (s *latestRoutingStore) PutInbox(_ context.Context, in application.Inbox) (bool, error) {
	s.received = append(s.received, in)
	return true, nil
}

func TestFeishuSocketReadsCurrentRoutingBeforeAcknowledging(t *testing.T) {
	ctx := context.Background()
	before := botResource("ash", "cli_original")
	cfg, err := decodeConfig(before)
	if err != nil {
		t.Fatal(err)
	}
	latest := before
	latest.Version++
	latest.Data = json.RawMessage(`{"app_id":"cli_original","agent_id":"new-agent","secret_ref":"secret","enabled_commands":["/new"]}`)
	store := &latestRoutingStore{}
	store.bindings = append(store.bindings, latest)
	m := New(store, fixtureCredentials{}, nil)
	key := scopeKey(before.Tenant, before.ID)
	connected := socketSpec{resource: before, cfg: cfg}
	msg := []byte(`{"schema":"2.0","header":{"app_id":"cli_original","event_type":"im.message.receive_v1"},"event":{"sender":{"sender_type":"user","sender_id":{"open_id":"ou_operator"}},"message":{"message_id":"om_new","chat_id":"oc_private","chat_type":"p2p","message_type":"text","content":"{\"text\":\"/new\"}"}}}`)
	if err := m.receiveSocketEvent(ctx, key, connected, msg, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.received) != 1 {
		t.Fatalf("expected one accepted message, got %d", len(store.received))
	}
	var meta inboxMetadata
	if err := json.Unmarshal([]byte(store.received[0].Payload), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.BindingVersion != latest.Version || meta.Command != "/new" || !meta.Authorized {
		t.Fatalf("received message did not use the new routing policy: %+v", meta)
	}
	store.bindings[0] = botResource("ash", "cli_replacement")
	if err := m.receiveSocketEvent(ctx, key, connected, msg, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.received) != 1 {
		t.Fatal("obsolete application must not accept new events for its replacement")
	}
}
