package bootstrap

import (
	"testing"
	"time"
)

func TestResolveEventBusDefaultsAndOverrides(t *testing.T) {
	cfg := &Config{
		Constant:    NewConstant(),
		Environment: &Environment{},
	}

	resolved := cfg.ResolveEventBus()
	if resolved.Mode != "sync" {
		t.Fatalf("expected default mode sync, got %q", resolved.Mode)
	}
	if resolved.WorkerCount != cfg.Constant.EventBus.DefaultWorkerCount {
		t.Fatalf("expected default worker count %d, got %d", cfg.Constant.EventBus.DefaultWorkerCount, resolved.WorkerCount)
	}
	if resolved.QueueSize != cfg.Constant.EventBus.DefaultQueueSize {
		t.Fatalf("expected default queue size %d, got %d", cfg.Constant.EventBus.DefaultQueueSize, resolved.QueueSize)
	}
	if resolved.HandlerTimeout != cfg.Constant.EventBus.DefaultHandlerTimeout {
		t.Fatalf("expected default handler timeout %v, got %v", cfg.Constant.EventBus.DefaultHandlerTimeout, resolved.HandlerTimeout)
	}
	if resolved.ShutdownTimeout != cfg.Constant.EventBus.DefaultShutdownTimeout {
		t.Fatalf("expected default shutdown timeout %v, got %v", cfg.Constant.EventBus.DefaultShutdownTimeout, resolved.ShutdownTimeout)
	}

	cfg.Environment.EventBus = EventBusConfig{
		Mode:            "  ASYNC ",
		WorkerCount:     12,
		QueueSize:       512,
		HandlerTimeout:  8 * time.Second,
		ShutdownTimeout: 10 * time.Second,
	}

	overridden := cfg.ResolveEventBus()
	if overridden.Mode != "async" || overridden.WorkerCount != 12 || overridden.QueueSize != 512 ||
		overridden.HandlerTimeout != 8*time.Second || overridden.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected overridden config: %+v", overridden)
	}
}
