package event

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// EventType identifies a domain event key in the central event bus map.
type EventType string

// Event is implemented by every concrete domain event type.
// Each concrete type encapsulates its own string key via EventType().
type Event interface {
	EventType() EventType
	OccurredAt() time.Time
}

// BaseEvent provides a default OccurredAt implementation for domain events.
type BaseEvent struct {
	At time.Time
}

// OccurredAt returns At in UTC if non-zero, or the current UTC timestamp otherwise.
func (b BaseEvent) OccurredAt() time.Time {
	if b.At.IsZero() {
		return time.Now().UTC()
	}
	return b.At.UTC()
}

// Handler reacts to a raised domain event.
type Handler func(ctx context.Context, ev Event) error

// Subscription represents an active handler registration in an event type's subscriber slice.
type Subscription interface {
	EventType() EventType
	Unsubscribe()
}

// Publisher declares owned event types in the central map and raises events after state changes.
type Publisher interface {
	Register(events ...Event)
	Publish(ctx context.Context, events ...Event) error
}

// Subscriber attaches handlers to event types in the central bus.
type Subscriber interface {
	Subscribe(eventType EventType, handler Handler) (Subscription, error)
}

// EventBus combines Publisher, Subscriber, and startup registration validation on the central node.
type EventBus interface {
	Publisher
	Subscriber
	Validate() error
}

// Register registers one or more concrete event types with pub (nil-safe).
func Register(pub Publisher, events ...Event) {
	if pub == nil || len(events) == 0 {
		return
	}
	pub.Register(events...)
}

// Subscribe attaches a strongly-typed handler to the slice for E's encapsulated EventType.
func Subscribe[E Event](sub Subscriber, fn func(context.Context, E) error) (Subscription, error) {
	if sub == nil {
		return nil, fmt.Errorf("event subscriber is nil")
	}
	var zero E
	et := EventType(strings.TrimSpace(string(zero.EventType())))
	if et == "" {
		return nil, fmt.Errorf("event type %T returned an empty EventType", zero)
	}
	if fn == nil {
		return nil, fmt.Errorf("handler for %q is nil", et)
	}
	return sub.Subscribe(et, func(ctx context.Context, raw Event) error {
		typed, ok := raw.(E)
		if !ok {
			return fmt.Errorf("event %q payload type mismatch: got %T", et, raw)
		}
		return fn(ctx, typed)
	})
}

// Publish publishes one or more domain events when pub is configured (nil-safe).
func Publish(ctx context.Context, pub Publisher, events ...Event) error {
	if pub == nil || len(events) == 0 {
		return nil
	}
	return pub.Publish(ctx, events...)
}
