package feishu

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/agent-core/internal/application"
	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

func TestSlowInboxChatDoesNotBlockOtherChat(t *testing.T) {
	f := &inboxFixture{
		pending: []application.Inbox{
			{Tenant: "project", BindingID: "bot", MessageID: "om_slow", ChatID: "p2p:oc_slow", Sender: "ou_slow", Text: "blocked", Payload: `{"app_id":"cli_bot"}`},
			{Tenant: "project", BindingID: "bot", MessageID: "om_free", ChatID: "p2p:oc_free", Sender: "ou_free", Text: "healthy", Payload: `{"app_id":"cli_bot"}`},
		},
		slowStarted: make(chan struct{}, 1),
		unblock:     make(chan struct{}),
		submitted:   make(chan string, 1),
		retried:     make(chan string, 1),
	}
	m := New(f, fixtureCredentials{}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.runInbox(ctx) }()
	defer func() { cancel(); <-done }()
	select {
	case <-f.slowStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("slow chat did not start")
	}
	select {
	case got := <-f.submitted:
		if got != "om_free" {
			t.Fatalf("submitted %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a stalled Feishu chat blocked another chat")
	}
	close(f.unblock)
	select {
	case got := <-f.retried:
		if got != "om_slow" {
			t.Fatalf("recorded retry for %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failed receipt was not handed to durable retry")
	}
}

type inboxFixture struct {
	application.Store
	mu                 sync.Mutex
	pending            []application.Inbox
	slowStarted        chan struct{}
	unblock            chan struct{}
	submitted, retried chan string
}

func (f *inboxFixture) InboxPending(context.Context, int) ([]application.Inbox, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]application.Inbox(nil), f.pending...), nil
}

func (f *inboxFixture) GetResource(_ context.Context, _, kind, id string, _ int64) (domain.Resource, error) {
	if kind == "feishu" {
		return botResource(id, "cli_bot"), nil
	}
	return domain.Resource{ID: id, Enabled: true}, nil
}

func (f *inboxFixture) ChannelConversation(ctx context.Context, in application.Inbox, _ string, _ bool) (domain.Conversation, error) {
	if in.MessageID == "om_slow" {
		f.slowStarted <- struct{}{}
		select {
		case <-f.unblock:
			return domain.Conversation{}, errors.New("temporary storage error")
		case <-ctx.Done():
			return domain.Conversation{}, ctx.Err()
		}
	}
	return domain.Conversation{ID: "conversation"}, nil
}

func (f *inboxFixture) Submit(_ context.Context, _ domain.Principal, _ string, _ domain.Input, _, _ string, origin *domain.Origin) (domain.Run, error) {
	f.removePending(origin.MessageID)
	f.submitted <- origin.MessageID
	return domain.Run{ID: "run"}, nil
}

func (f *inboxFixture) RetryInbox(_ context.Context, in application.Inbox, detail string) error {
	if detail == "" {
		return errors.New("missing retry detail")
	}
	f.removePending(in.MessageID)
	f.retried <- in.MessageID
	return nil
}

func (f *inboxFixture) RejectInbox(_ context.Context, in application.Inbox, _ string) error {
	f.removePending(in.MessageID)
	return nil
}

func (f *inboxFixture) removePending(messageID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, in := range f.pending {
		if in.MessageID == messageID {
			f.pending = append(f.pending[:i], f.pending[i+1:]...)
			return
		}
	}
}
