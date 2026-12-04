package runtime

import (
	"sync"

	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

type Bus struct {
	mu            sync.Mutex
	subscriptions map[string]map[chan domain.Event]struct{}
}

func (b *Bus) Subscribe(tenant, conversation string) (<-chan domain.Event, func()) {
	key := tenant + "\x00" + conversation
	b.mu.Lock()
	if b.subscriptions == nil {
		b.subscriptions = make(map[string]map[chan domain.Event]struct{})
	}
	if b.subscriptions[key] == nil {
		b.subscriptions[key] = make(map[chan domain.Event]struct{})
	}
	c := make(chan domain.Event, 32)
	b.subscriptions[key][c] = struct{}{}
	b.mu.Unlock()
	return c, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subscriptions[key], c)
		if len(b.subscriptions[key]) == 0 {
			delete(b.subscriptions, key)
		}
	}
}
func (b *Bus) Publish(tenant, conversation string, e domain.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for c := range b.subscriptions[tenant+"\x00"+conversation] {
		select {
		case c <- e:
		default:
		}
	}
}
