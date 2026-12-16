package inmemory

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime/debug"

	"github.com/Doratou/Backend/internal/domain/event"
)

type asyncJob struct {
	ctx   context.Context
	ev    event.Event
	entry handlerEntry
}

// Start launches the fixed-size worker pool when running in ModeAsync.
// Calling Start in ModeSync or calling it more than once is a safe no-op.
func (b *InMemoryBus) Start(_ context.Context) {
	if b == nil || b.cfg.Mode != ModeAsync {
		return
	}

	b.stateMu.Lock()
	defer b.stateMu.Unlock()

	if b.started || b.closed {
		return
	}

	b.queue = make(chan asyncJob, b.cfg.QueueSize)
	b.started = true
	b.workerWG.Add(b.cfg.WorkerCount)
	for i := 0; i < b.cfg.WorkerCount; i++ {
		go b.runWorker()
	}

	log.Printf("EventBus started (mode: %s, workers: %d, queue_size: %d, handler_timeout: %s)",
		b.cfg.Mode, b.cfg.WorkerCount, b.cfg.QueueSize, b.cfg.HandlerTimeout)
}

// Shutdown closes the async queue and waits for queued handler jobs to drain up to ctx/ShutdownTimeout.
func (b *InMemoryBus) Shutdown(ctx context.Context) error {
	if b == nil {
		return nil
	}

	b.stateMu.Lock()
	if b.closed {
		b.stateMu.Unlock()
		return nil
	}
	b.closed = true
	started := b.started
	queue := b.queue
	b.stateMu.Unlock()

	if !started || queue == nil {
		return nil
	}

	close(queue)

	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), b.cfg.ShutdownTimeout)
		defer cancel()
	} else if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, b.cfg.ShutdownTimeout)
		defer cancel()
	}

	done := make(chan struct{})
	go func() {
		b.workerWG.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("eventbus shutdown timed out: %w", ctx.Err())
	}
}

func (b *InMemoryBus) dispatchSync(ctx context.Context, et event.EventType, ev event.Event, entries []handlerEntry) error {
	var errs []error
	for _, entry := range entries {
		if err := runHandler(ctx, et, ev, entry.fn); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (b *InMemoryBus) dispatchAsync(ctx context.Context, et event.EventType, ev event.Event, entries []handlerEntry) error {
	detached := context.WithoutCancel(ctx)

	b.stateMu.RLock()
	if b.closed {
		b.stateMu.RUnlock()
		return ErrBusClosed
	}
	if !b.started || b.queue == nil {
		b.stateMu.RUnlock()
		log.Printf("[EVENTBUS WARNING] async bus not started; running %q handlers synchronously", et)
		return b.dispatchSync(detached, et, ev, entries)
	}

	var overflow []handlerEntry
	for _, entry := range entries {
		job := asyncJob{ctx: detached, ev: ev, entry: entry}
		select {
		case b.queue <- job:
		default:
			overflow = append(overflow, entry)
		}
	}
	b.stateMu.RUnlock()

	if len(overflow) > 0 {
		log.Printf("[EVENTBUS WARNING] async queue full (cap=%d); running %d handler(s) for %q synchronously",
			cap(b.queue), len(overflow), et)
		var errs []error
		for _, entry := range overflow {
			execCtx, cancel := context.WithTimeout(detached, b.cfg.HandlerTimeout)
			err := runHandler(execCtx, et, ev, entry.fn)
			cancel()
			if err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}

	return nil
}

func (b *InMemoryBus) runWorker() {
	defer b.workerWG.Done()

	for job := range b.queue {
		et := normalizeEventType(job.ev.EventType())
		execCtx, cancel := context.WithTimeout(job.ctx, b.cfg.HandlerTimeout)
		err := runHandler(execCtx, et, job.ev, job.entry.fn)
		cancel()
		if err != nil {
			log.Printf("[EVENTBUS ERROR] async handler failed for event %q: %v", et, err)
		}
	}
}

func runHandler(ctx context.Context, et event.EventType, ev event.Event, fn event.Handler) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("event %q handler panicked: %v\n%s", et, r, debug.Stack())
		}
	}()
	return fn(ctx, ev)
}
