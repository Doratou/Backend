package inmemory_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
)

type testOrderCreated struct {
	event.BaseEvent
	OrderID int64
}

func (testOrderCreated) EventType() event.EventType { return "test.order_created" }

type testAuditLogged struct {
	event.BaseEvent
	OrderID int64
}

func (testAuditLogged) EventType() event.EventType { return "test.audit_logged" }

func TestInMemoryBus_ValidateAndRegistration(t *testing.T) {
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})

	// Subscribed but not registered -> Validate must fail.
	sub, err := event.Subscribe(bus, func(context.Context, testOrderCreated) error { return nil })
	if err != nil {
		t.Fatalf("unexpected subscribe error: %v", err)
	}
	if err := bus.Validate(); err == nil || !strings.Contains(err.Error(), "test.order_created") {
		t.Fatalf("expected validation error mentioning test.order_created, got %v", err)
	}

	// Unsubscribing an unregistered event clears the validation error.
	sub.Unsubscribe()
	if err := bus.Validate(); err != nil {
		t.Fatalf("expected nil validation error after unsubscribe, got %v", err)
	}

	// Subscribing before Register passes once publisher registers.
	if _, err := event.Subscribe(bus, func(context.Context, testOrderCreated) error { return nil }); err != nil {
		t.Fatalf("unexpected subscribe error: %v", err)
	}
	bus.Register(testOrderCreated{})
	if err := bus.Validate(); err != nil {
		t.Fatalf("expected nil validation error after Register, got %v", err)
	}

	// Publishing unregistered event returns ErrEventNotRegistered.
	if err := bus.Publish(context.Background(), testAuditLogged{OrderID: 1}); !errors.Is(err, inmemory.ErrEventNotRegistered) {
		t.Fatalf("expected ErrEventNotRegistered, got %v", err)
	}
}

func TestInMemoryBus_SyncFanOutErrorJoiningPanicRecoveryAndUnsubscribe(t *testing.T) {
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
	bus.Register(testOrderCreated{})

	var secondRan, thirdRan atomic.Int32
	errFirst := errors.New("first failed")

	sub1, err := event.Subscribe(bus, func(context.Context, testOrderCreated) error {
		return errFirst
	})
	if err != nil {
		t.Fatalf("subscribe 1: %v", err)
	}
	_, err = event.Subscribe(bus, func(context.Context, testOrderCreated) error {
		secondRan.Add(1)
		panic("boom in second")
	})
	if err != nil {
		t.Fatalf("subscribe 2: %v", err)
	}
	_, err = event.Subscribe(bus, func(_ context.Context, ev testOrderCreated) error {
		if ev.OrderID != 42 {
			t.Errorf("expected OrderID=42, got %d", ev.OrderID)
		}
		thirdRan.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe 3: %v", err)
	}

	err = bus.Publish(context.Background(), testOrderCreated{OrderID: 42})
	if !errors.Is(err, errFirst) {
		t.Fatalf("expected joined error to include errFirst, got %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "boom in second") {
		t.Fatalf("expected joined error to include panic message, got %v", err)
	}
	if secondRan.Load() != 1 || thirdRan.Load() != 1 {
		t.Fatalf("expected remaining slice handlers to run, got second=%d third=%d", secondRan.Load(), thirdRan.Load())
	}

	// Unsubscribe first handler; subsequent publish only hits remaining two.
	sub1.Unsubscribe()
	sub1.Unsubscribe() // idempotent

	err = bus.Publish(context.Background(), testOrderCreated{OrderID: 42})
	if errors.Is(err, errFirst) {
		t.Fatalf("did not expect errFirst after unsubscribe, got %v", err)
	}
	if secondRan.Load() != 2 || thirdRan.Load() != 2 {
		t.Fatalf("expected second=2 third=2, got %d %d", secondRan.Load(), thirdRan.Load())
	}
}

func TestInMemoryBus_ReentrantPublishNoDeadlock(t *testing.T) {
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
	bus.Register(testOrderCreated{}, testAuditLogged{})

	var audited atomic.Int64
	if _, err := event.Subscribe(bus, func(_ context.Context, ev testAuditLogged) error {
		audited.Store(ev.OrderID)
		return nil
	}); err != nil {
		t.Fatalf("subscribe audit: %v", err)
	}
	if _, err := event.Subscribe(bus, func(ctx context.Context, ev testOrderCreated) error {
		return bus.Publish(ctx, testAuditLogged{OrderID: ev.OrderID})
	}); err != nil {
		t.Fatalf("subscribe order: %v", err)
	}

	if err := bus.Publish(context.Background(), testOrderCreated{OrderID: 77}); err != nil {
		t.Fatalf("unexpected publish error: %v", err)
	}
	if audited.Load() != 77 {
		t.Fatalf("expected re-entrant publish to deliver OrderID=77, got %d", audited.Load())
	}
}

func TestInMemoryBus_AsyncWorkerPoolBoundsAndShutdown(t *testing.T) {
	const maxWorkers = 2
	bus := inmemory.NewInMemoryBus(inmemory.Config{
		Mode:            inmemory.ModeAsync,
		WorkerCount:     maxWorkers,
		QueueSize:       32,
		HandlerTimeout:  2 * time.Second,
		ShutdownTimeout: 3 * time.Second,
	})
	bus.Register(testOrderCreated{})

	var active atomic.Int32
	var maxSeen atomic.Int32
	var processed atomic.Int32
	var mu sync.Mutex
	var canceledObserved bool

	for i := 0; i < 4; i++ {
		if _, err := event.Subscribe(bus, func(ctx context.Context, ev testOrderCreated) error {
			cur := active.Add(1)
			for {
				prev := maxSeen.Load()
				if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			if ctx.Err() != nil {
				mu.Lock()
				canceledObserved = true
				mu.Unlock()
			}
			active.Add(-1)
			processed.Add(1)
			return nil
		}); err != nil {
			t.Fatalf("subscribe: %v", err)
		}
	}

	bus.Start(context.Background())

	// Publish with an already-canceled caller ctx to confirm async jobs detach cancellation.
	reqCtx, cancelReq := context.WithCancel(context.Background())
	for i := 0; i < 4; i++ {
		if err := bus.Publish(reqCtx, testOrderCreated{OrderID: int64(i + 1)}); err != nil {
			t.Fatalf("unexpected publish error: %v", err)
		}
	}
	cancelReq()

	if err := bus.Shutdown(context.Background()); err != nil {
		t.Fatalf("unexpected shutdown error: %v", err)
	}

	if processed.Load() != 16 {
		t.Fatalf("expected 16 handler invocations drained before shutdown, got %d", processed.Load())
	}
	if maxSeen.Load() > maxWorkers {
		t.Fatalf("worker pool exceeded maxWorkers=%d (saw %d concurrent)", maxWorkers, maxSeen.Load())
	}
	mu.Lock()
	if canceledObserved {
		mu.Unlock()
		t.Fatal("async handler observed canceled caller context")
	}
	mu.Unlock()

	if err := bus.Publish(context.Background(), testOrderCreated{OrderID: 99}); !errors.Is(err, inmemory.ErrBusClosed) {
		t.Fatalf("expected ErrBusClosed after Shutdown, got %v", err)
	}
}
