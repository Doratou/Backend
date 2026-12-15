package bootstrap

import (
	"strings"
	"time"
)

// ResolvedEventBus holds in-process EventBus settings after merging environment overrides
// with defaults defined in Constant.EventBus.
type ResolvedEventBus struct {
	Mode            string
	WorkerCount     int
	QueueSize       int
	HandlerTimeout  time.Duration
	ShutdownTimeout time.Duration
}

// ResolveEventBus merges Environment.EventBus settings with Constant.EventBus defaults.
func (c *Config) ResolveEventBus() ResolvedEventBus {
	var env EventBusConfig
	var def EventBusConst
	if c != nil {
		if c.Environment != nil {
			env = c.Environment.EventBus
		}
		if c.Constant != nil {
			def = c.Constant.EventBus
		}
	}

	mode := strings.ToLower(pickNonEmpty(env.Mode, def.DefaultMode))
	if mode != "sync" && mode != "async" {
		mode = strings.ToLower(pickNonEmpty(def.DefaultMode, "sync"))
	}

	return ResolvedEventBus{
		Mode:            mode,
		WorkerCount:     pickPositive(env.WorkerCount, def.DefaultWorkerCount),
		QueueSize:       pickPositive(env.QueueSize, def.DefaultQueueSize),
		HandlerTimeout:  pickPositive(env.HandlerTimeout, def.DefaultHandlerTimeout),
		ShutdownTimeout: pickPositive(env.ShutdownTimeout, def.DefaultShutdownTimeout),
	}
}
