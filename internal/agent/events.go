package agent

import (
	"sync"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type eventBus struct {
	mu            sync.Mutex
	next          uint64
	subscriptions map[string]map[uint64]chan core.Delta
}

func (b *eventBus) subscribe(tenant, conversation string) (<-chan core.Delta, func()) {
	b.mu.Lock()
	if b.subscriptions == nil {
		b.subscriptions = map[string]map[uint64]chan core.Delta{}
	}
	key := tenant + "\x00" + conversation
	if b.subscriptions[key] == nil {
		b.subscriptions[key] = map[uint64]chan core.Delta{}
	}
	b.next++
	id := b.next
	ch := make(chan core.Delta, 64)
	b.subscriptions[key][id] = ch
	b.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if current, ok := b.subscriptions[key][id]; ok {
				delete(b.subscriptions[key], id)
				close(current)
			}
			if len(b.subscriptions[key]) == 0 {
				delete(b.subscriptions, key)
			}
		})
	}
}
func (b *eventBus) emit(delta core.Delta) {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := delta.TenantID + "\x00" + delta.ConversationID
	for id, ch := range b.subscriptions[key] {
		select {
		case ch <- delta:
		default:
			close(ch)
			delete(b.subscriptions[key], id)
		}
	}
	if len(b.subscriptions[key]) == 0 {
		delete(b.subscriptions, key)
	}
}
func (b *eventBus) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, entries := range b.subscriptions {
		for _, ch := range entries {
			close(ch)
		}
	}
	b.subscriptions = nil
}
