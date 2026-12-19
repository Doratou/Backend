package redis

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/repository/cache"
	"github.com/redis/go-redis/v9"
)

type fakeHashEntry struct {
	version int64
	data    []byte
}

type fakeRedisCmdable struct {
	redis.Cmdable
	mu      sync.Mutex
	hashes  map[string]fakeHashEntry
	locks   map[string]string
	forceEr error
}

func newFakeRedisCmdable() *fakeRedisCmdable {
	return &fakeRedisCmdable{
		hashes: make(map[string]fakeHashEntry),
		locks:  make(map[string]string),
	}
}

func (f *fakeRedisCmdable) HGet(_ context.Context, key, field string) *redis.StringCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceEr != nil {
		return redis.NewStringResult("", f.forceEr)
	}
	entry, ok := f.hashes[key]
	if !ok {
		return redis.NewStringResult("", redis.Nil)
	}
	switch field {
	case cacheAsideFieldData:
		return redis.NewStringResult(string(entry.data), nil)
	case cacheAsideFieldVersion:
		return redis.NewStringResult(strconv.FormatInt(entry.version, 10), nil)
	default:
		return redis.NewStringResult("", redis.Nil)
	}
}

func (f *fakeRedisCmdable) SetNX(_ context.Context, key string, value interface{}, _ time.Duration) *redis.BoolCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceEr != nil {
		return redis.NewBoolResult(false, f.forceEr)
	}
	if _, exists := f.locks[key]; exists {
		return redis.NewBoolResult(false, nil)
	}
	f.locks[key] = value.(string)
	return redis.NewBoolResult(true, nil)
}

func (f *fakeRedisCmdable) Del(_ context.Context, keys ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceEr != nil {
		return redis.NewIntResult(0, f.forceEr)
	}
	var deleted int64
	for _, k := range keys {
		if _, ok := f.hashes[k]; ok {
			delete(f.hashes, k)
			deleted++
		}
		if _, ok := f.locks[k]; ok {
			delete(f.locks, k)
			deleted++
		}
	}
	return redis.NewIntResult(deleted, nil)
}

func (f *fakeRedisCmdable) EvalSha(ctx context.Context, sha1 string, keys []string, args ...interface{}) *redis.Cmd {
	switch sha1 {
	case setVersionedCacheScript.Hash():
		return f.Eval(ctx, "HSET", keys, args...)
	case releaseCacheAsideLockScript.Hash():
		return f.Eval(ctx, `redis.call("DEL", KEYS[1])`, keys, args...)
	default:
		cmd := redis.NewCmd(ctx)
		cmd.SetErr(errors.New("NOSCRIPT No matching script. Please use EVAL."))
		return cmd
	}
}

func (f *fakeRedisCmdable) Eval(_ context.Context, script string, keys []string, args ...interface{}) *redis.Cmd {
	f.mu.Lock()
	defer f.mu.Unlock()

	cmd := redis.NewCmd(context.Background())
	if f.forceEr != nil {
		cmd.SetErr(f.forceEr)
		return cmd
	}

	switch {
	case strings.Contains(script, "HSET"):
		key := keys[0]
		ver, _ := strconv.ParseInt(args[0].(string), 10, 64)
		var data []byte
		switch v := args[1].(type) {
		case []byte:
			data = append([]byte(nil), v...)
		case string:
			data = []byte(v)
		}
		if cur, ok := f.hashes[key]; ok && cur.version > ver {
			cmd.SetVal(int64(0))
			return cmd
		}
		f.hashes[key] = fakeHashEntry{version: ver, data: data}
		cmd.SetVal(int64(1))
	case strings.Contains(script, `redis.call("DEL", KEYS[1])`):
		lockKey := keys[0]
		owner := args[0].(string)
		if cur, ok := f.locks[lockKey]; ok && cur == owner {
			delete(f.locks, lockKey)
			cmd.SetVal(int64(1))
		} else {
			cmd.SetVal(int64(0))
		}
	default:
		cmd.SetErr(errors.New("unexpected script"))
	}
	return cmd
}

func TestCacheAsideStore_SingleflightCoalescesConcurrentMisses(t *testing.T) {
	rdb := newFakeRedisCmdable()
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}

	var calls atomic.Int32
	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)

	results := make([][]byte, goroutines)
	errs := make([]error, goroutines)

	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = store.GetOrLoad(context.Background(), "doratou:test:sf", time.Minute, func(context.Context) (cache.VersionedEntry, error) {
				calls.Add(1)
				time.Sleep(30 * time.Millisecond)
				return cache.VersionedEntry{Version: 1, Payload: []byte(`{"ok":true}`)}, nil
			})
		}(i)
	}
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("loader calls = %d, want 1", got)
	}
	for i := range goroutines {
		if errs[i] != nil {
			t.Fatalf("goroutine %d unexpected err: %v", i, errs[i])
		}
		if string(results[i]) != `{"ok":true}` {
			t.Fatalf("goroutine %d payload = %q, want %q", i, results[i], `{"ok":true}`)
		}
	}

	// Lock must be released after load.
	rdb.mu.Lock()
	_, lockStillHeld := rdb.locks["doratou:test:sf:lock"]
	rdb.mu.Unlock()
	if lockStillHeld {
		t.Fatal("distributed lock was not released")
	}

	// Subsequent call hits Redis without invoking loader.
	got, err := store.GetOrLoad(context.Background(), "doratou:test:sf", time.Minute, func(context.Context) (cache.VersionedEntry, error) {
		calls.Add(1)
		return cache.VersionedEntry{}, errors.New("should not be called")
	})
	if err != nil {
		t.Fatalf("cached GetOrLoad unexpected err: %v", err)
	}
	if string(got) != `{"ok":true}` || calls.Load() != 1 {
		t.Fatalf("expected cache hit with 1 total loader call, got payload=%q calls=%d", got, calls.Load())
	}
}

func TestCacheAsideStore_SetIfNewerRejectsStaleVersion(t *testing.T) {
	rdb := newFakeRedisCmdable()
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}
	ctx := context.Background()

	if err := store.SetIfNewer(ctx, "doratou:test:ver", cache.VersionedEntry{Version: 2, Payload: []byte("v2")}, time.Minute); err != nil {
		t.Fatalf("SetIfNewer v2 err: %v", err)
	}
	// Older version must not overwrite v2.
	if err := store.SetIfNewer(ctx, "doratou:test:ver", cache.VersionedEntry{Version: 1, Payload: []byte("v1")}, time.Minute); err != nil {
		t.Fatalf("SetIfNewer v1 err: %v", err)
	}
	got, _ := store.getPayload(ctx, "doratou:test:ver")
	if string(got) != "v2" {
		t.Fatalf("payload after stale write = %q, want %q", got, "v2")
	}

	// Newer version overwrites v2.
	if err := store.SetIfNewer(ctx, "doratou:test:ver", cache.VersionedEntry{Version: 3, Payload: []byte("v3")}, time.Minute); err != nil {
		t.Fatalf("SetIfNewer v3 err: %v", err)
	}
	got, _ = store.getPayload(ctx, "doratou:test:ver")
	if string(got) != "v3" {
		t.Fatalf("payload after v3 write = %q, want %q", got, "v3")
	}
}

func TestCacheAsideStore_LockContentionWaitsThenFailsOpen(t *testing.T) {
	rdb := newFakeRedisCmdable()
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}
	ctx := context.Background()

	// Case 1: another instance holds lock and populates Redis during backoff.
	rdb.mu.Lock()
	rdb.locks["doratou:test:wait:lock"] = "other-instance"
	rdb.mu.Unlock()

	go func() {
		time.Sleep(20 * time.Millisecond)
		rdb.mu.Lock()
		rdb.hashes["doratou:test:wait"] = fakeHashEntry{version: 1, data: []byte("from-peer")}
		rdb.mu.Unlock()
	}()

	var loaderCalled atomic.Bool
	got, err := store.GetOrLoad(ctx, "doratou:test:wait", time.Minute, func(context.Context) (cache.VersionedEntry, error) {
		loaderCalled.Store(true)
		return cache.VersionedEntry{Version: 1, Payload: []byte("from-loader")}, nil
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if loaderCalled.Load() || string(got) != "from-peer" {
		t.Fatalf("expected peer cache hit, got=%q loaderCalled=%v", got, loaderCalled.Load())
	}

	// Case 2: lock held and never populated -> fails open to loader.
	rdb.mu.Lock()
	rdb.locks["doratou:test:open:lock"] = "stuck-instance"
	rdb.mu.Unlock()

	got, err = store.GetOrLoad(ctx, "doratou:test:open", time.Minute, func(context.Context) (cache.VersionedEntry, error) {
		return cache.VersionedEntry{Version: 1, Payload: []byte("fallback")}, nil
	})
	if err != nil || string(got) != "fallback" {
		t.Fatalf("expected fail-open fallback, got=%q err=%v", got, err)
	}
}

func TestCacheAsideStore_RedisOutageFailsOpen(t *testing.T) {
	rdb := newFakeRedisCmdable()
	rdb.forceEr = errors.New("redis connection refused")
	store := &cacheAsideStore{rdb: rdb, lockTTL: time.Second}

	got, err := store.GetOrLoad(context.Background(), "doratou:test:err", time.Minute, func(context.Context) (cache.VersionedEntry, error) {
		return cache.VersionedEntry{Version: 1, Payload: []byte("db-ok")}, nil
	})
	if err != nil || string(got) != "db-ok" {
		t.Fatalf("expected fail-open on redis error, got=%q err=%v", got, err)
	}
}
