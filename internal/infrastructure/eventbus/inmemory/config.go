package inmemory

import (
	"errors"
	"strings"
	"time"
)

var (
	// ErrBusClosed is returned when publishing to an async bus after Shutdown has started.
	ErrBusClosed = errors.New("eventbus: bus is closed")

	// ErrEventNotRegistered is returned when publishing an event whose EventType was not registered.
	ErrEventNotRegistered = errors.New("eventbus: event type is not registered")
)

// DispatchMode controls how InMemoryBus executes subscriber handlers.
type DispatchMode string

const (
	ModeSync  DispatchMode = "sync"
	ModeAsync DispatchMode = "async"
)

// Config configures InMemoryBus dispatch behavior and worker pool bounds.
type Config struct {
	Mode            DispatchMode
	WorkerCount     int
	QueueSize       int
	HandlerTimeout  time.Duration
	ShutdownTimeout time.Duration
}

func (c Config) withDefaults() Config {
	mode := DispatchMode(strings.ToLower(strings.TrimSpace(string(c.Mode))))
	if mode != ModeAsync {
		mode = ModeSync
	}
	c.Mode = mode
	if c.WorkerCount <= 0 {
		c.WorkerCount = 4
	}
	if c.QueueSize <= 0 {
		c.QueueSize = 256
	}
	if c.HandlerTimeout <= 0 {
		c.HandlerTimeout = 5 * time.Second
	}
	if c.ShutdownTimeout <= 0 {
		c.ShutdownTimeout = 5 * time.Second
	}
	return c
}
