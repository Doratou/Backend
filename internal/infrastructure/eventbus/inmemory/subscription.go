package inmemory

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/Doratou/Backend/internal/domain/event"
)

type handlerEntry struct {
	id uint64
	fn event.Handler
}

type subscription struct {
	bus       *InMemoryBus
	eventType event.EventType
	id        uint64
	once      sync.Once
}

func (s *subscription) EventType() event.EventType {
	return s.eventType
}

func (s *subscription) Unsubscribe() {
	s.once.Do(func() {
		if s.bus != nil {
			s.bus.unsubscribe(s.eventType, s.id)
		}
	})
}

// Subscribe appends handler to the subscriber slice for et and returns a Subscription handle.
func (b *InMemoryBus) Subscribe(et event.EventType, handler event.Handler) (event.Subscription, error) {
	if b == nil {
		return nil, errors.New("eventbus: bus is nil")
	}
	et = normalizeEventType(et)
	if et == "" {
		return nil, errors.New("eventbus: event type must not be empty")
	}
	if handler == nil {
		return nil, fmt.Errorf("eventbus: handler for %q must not be nil", et)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.nextID++
	id := b.nextID
	b.handlers[et] = append(b.handlers[et], handlerEntry{id: id, fn: handler})

	return &subscription{
		bus:       b,
		eventType: et,
		id:        id,
	}, nil
}

func (b *InMemoryBus) unsubscribe(et event.EventType, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	entries := b.handlers[et]
	for i, entry := range entries {
		if entry.id == id {
			remaining := make([]handlerEntry, 0, len(entries)-1)
			remaining = append(remaining, entries[:i]...)
			remaining = append(remaining, entries[i+1:]...)
			if len(remaining) == 0 {
				if _, isReg := b.registered[et]; isReg {
					b.handlers[et] = nil
				} else {
					delete(b.handlers, et)
				}
			} else {
				b.handlers[et] = remaining
			}
			return
		}
	}
}

func (b *InMemoryBus) snapshotHandlers(et event.EventType) ([]handlerEntry, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	_, isRegistered := b.registered[et]
	entries := b.handlers[et]
	if len(entries) == 0 {
		return nil, isRegistered
	}
	copied := make([]handlerEntry, len(entries))
	copy(copied, entries)
	return copied, isRegistered
}

func normalizeEventType(et event.EventType) event.EventType {
	return event.EventType(strings.TrimSpace(string(et)))
}
