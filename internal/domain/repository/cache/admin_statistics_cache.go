package cache

import (
	"context"
	"time"
)

// AdminStatisticsCache stores snapshots and coordinates their refresh across app instances.
type AdminStatisticsCache interface {
	Get(context.Context, string) ([]byte, error)
	Set(context.Context, string, []byte, time.Duration) error
	Acquire(context.Context, string, string, time.Duration) (bool, error)
	Release(context.Context, string, string)
}
