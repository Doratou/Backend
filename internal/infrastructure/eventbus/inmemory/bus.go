package inmemory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/Doratou/Backend/internal/domain/event"
)

// InMemoryBus is a thread-safe central event hub mapping EventType keys to handler slices.
// It supports both synchronous dispatch and bounded worker-pool asynchronous dispatch.
type InMemoryBus struct {
	cfg Config

	mu         sync.RWMutex
	handlers   map[event.EventType][]handlerEntry
	registered map[event.EventType]struct{}
	nextID     uint64

	stateMu  sync.RWMutex
	started  bool
	closed   bool
	queue    chan asyncJob
	workerWG sync.WaitGroup
}

// NewInMemoryBus constructs a central InMemoryBus configured with cfg.
func NewInMemoryBus(cfg Config) *InMemoryBus {
	return &InMemoryBus{
		cfg:        cfg.withDefaults(),
		handlers:   make(map[event.EventType][]handlerEntry),
		registered: make(map[event.EventType]struct{}),
	}
}

// Register declares concrete event types owned by publishers in the central bus map.
func (b *InMemoryBus) Register(events ...event.Event) {
	if b == nil || len(events) == 0 {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	for _, ev := range events {
		if ev == nil {
			continue
		}
		et := normalizeEventType(ev.EventType())
		if et == "" {
			continue
		}
		b.registered[et] = struct{}{}
		if _, exists := b.handlers[et]; !exists {
			b.handlers[et] = nil
		}
	}
}

// Validate ensures every subscribed event type has been registered by a publisher.
func (b *InMemoryBus) Validate() error {
	if b == nil {
		return errors.New("eventbus: bus is nil")
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	var missing []string
	for et, entries := range b.handlers {
		if len(entries) == 0 {
			continue
		}
		if _, ok := b.registered[et]; !ok {
			missing = append(missing, string(et))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("eventbus: subscribed to unregistered event types: %s", strings.Join(missing, ", "))
	}
	return nil
}

// Publish dispatches each event to its registered handler slice.
// In ModeSync, all handlers execute inline and any errors/panics are joined.
// In ModeAsync, jobs are queued onto the bounded worker pool (falling back inline if the queue is full).
func (b *InMemoryBus) Publish(ctx context.Context, events ...event.Event) error {
	if b == nil {
		return errors.New("eventbus: bus is nil")
	}
	if len(events) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var errs []error
	for _, ev := range events {
		if ev == nil {
			continue
		}
		et := normalizeEventType(ev.EventType())
		if et == "" {
			errs = append(errs, errors.New("eventbus: cannot publish event with empty EventType"))
			continue
		}

		entries, isRegistered := b.snapshotHandlers(et)
		if !isRegistered {
			errs = append(errs, fmt.Errorf("%w: %s", ErrEventNotRegistered, et))
			continue
		}
		if len(entries) == 0 {
			continue
		}

		if b.cfg.Mode == ModeAsync {
			if err := b.dispatchAsync(ctx, et, ev, entries); err != nil {
				errs = append(errs, err)
			}
			continue
		}

		if err := b.dispatchSync(ctx, et, ev, entries); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
