package event_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/event"
)

type sampleEvent struct {
	event.BaseEvent
	Value string
}

func (sampleEvent) EventType() event.EventType { return "sample.created" }

type otherSameKeyEvent struct {
	event.BaseEvent
}

func (otherSameKeyEvent) EventType() event.EventType { return "sample.created" }

type emptyTypeEvent struct {
	event.BaseEvent
}

func (emptyTypeEvent) EventType() event.EventType { return "   " }

type stubBus struct {
	registered []event.Event
	published  []event.Event
	handlers   map[event.EventType]event.Handler
}

func (s *stubBus) Register(events ...event.Event) {
	s.registered = append(s.registered, events...)
}

func (s *stubBus) Publish(ctx context.Context, events ...event.Event) error {
	s.published = append(s.published, events...)
	for _, ev := range events {
		if h := s.handlers[ev.EventType()]; h != nil {
			if err := h(ctx, ev); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *stubBus) Subscribe(et event.EventType, h event.Handler) (event.Subscription, error) {
	if s.handlers == nil {
		s.handlers = make(map[event.EventType]event.Handler)
	}
	s.handlers[et] = h
	return stubSub{et: et}, nil
}

type stubSub struct{ et event.EventType }

func (s stubSub) EventType() event.EventType { return s.et }
func (s stubSub) Unsubscribe()               {}

func TestBaseEventOccurredAt(t *testing.T) {
	var b event.BaseEvent
	if b.OccurredAt().IsZero() {
		t.Fatal("expected non-zero OccurredAt when At is zero")
	}

	loc := time.FixedZone("IRST", 3*3600+30*60)
	ts := time.Date(2026, 12, 15, 22, 0, 0, 0, loc)
	b = event.BaseEvent{At: ts}
	if !b.OccurredAt().Equal(ts.UTC()) || b.OccurredAt().Location() != time.UTC {
		t.Fatalf("expected UTC timestamp %v, got %v", ts.UTC(), b.OccurredAt())
	}
}

func TestNilSafeHelpers(t *testing.T) {
	event.Register(nil, sampleEvent{})
	if err := event.Publish(context.Background(), nil, sampleEvent{}); err != nil {
		t.Fatalf("expected nil on nil publisher, got %v", err)
	}
	if err := event.Publish(context.Background(), &stubBus{}); err != nil {
		t.Fatalf("expected nil on empty events, got %v", err)
	}
}

func TestSubscribeValidationAndTypedDispatch(t *testing.T) {
	if _, err := event.Subscribe[sampleEvent](nil, func(context.Context, sampleEvent) error { return nil }); err == nil {
		t.Fatal("expected error for nil subscriber")
	}

	bus := &stubBus{}
	if _, err := event.Subscribe[emptyTypeEvent](bus, func(context.Context, emptyTypeEvent) error { return nil }); err == nil {
		t.Fatal("expected error for empty EventType")
	}
	if _, err := event.Subscribe[sampleEvent](bus, nil); err == nil {
		t.Fatal("expected error for nil handler")
	}

	var got string
	sub, err := event.Subscribe(bus, func(_ context.Context, ev sampleEvent) error {
		got = ev.Value
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected subscribe error: %v", err)
	}
	if sub.EventType() != "sample.created" {
		t.Fatalf("expected EventType sample.created, got %q", sub.EventType())
	}

	event.Register(bus, sampleEvent{})
	if len(bus.registered) != 1 {
		t.Fatalf("expected 1 registered event, got %d", len(bus.registered))
	}

	if err := event.Publish(context.Background(), bus, sampleEvent{Value: "ok"}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if got != "ok" {
		t.Fatalf("expected handler to receive Value='ok', got %q", got)
	}

	// Mismatched concrete struct sharing the same key should return an explicit type mismatch error.
	if err := event.Publish(context.Background(), bus, otherSameKeyEvent{}); err == nil {
		t.Fatal("expected type mismatch error")
	}

	// Propagates handler errors cleanly.
	boom := errors.New("boom")
	_, _ = event.Subscribe(bus, func(context.Context, sampleEvent) error { return boom })
	if err := event.Publish(context.Background(), bus, sampleEvent{}); !errors.Is(err, boom) {
		t.Fatalf("expected boom error, got %v", err)
	}
}
