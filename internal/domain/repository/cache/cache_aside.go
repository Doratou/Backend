package cache

import (
	"context"
	"time"
)

// VersionedEntry pairs a serialized cache payload with its monotonic version.
// A higher version always wins over a lower version during concurrent writes.
type VersionedEntry struct {
	Version int64
	Payload []byte
}

// CacheAsideStore coordinates L1 in-process singleflight coalescing and L2 Redis
// cache-aside with distributed atomic locks and version-guarded Lua writes.
type CacheAsideStore interface {
	// GetOrLoad returns a cached payload for key, or coordinates a single loader execution
	// across goroutines (L1 singleflight) and instances (L2 distributed lock).
	// On Redis failure or lock contention timeout, it fails open to loader.
	GetOrLoad(ctx context.Context, key string, ttl time.Duration, loader func(context.Context) (VersionedEntry, error)) ([]byte, error)

	// SetIfNewer atomically stores payload only if no newer version exists in Redis.
	SetIfNewer(ctx context.Context, key string, entry VersionedEntry, ttl time.Duration) error

	// Delete removes a cached key (e.g. on write invalidation).
	Delete(ctx context.Context, key string) error
}
