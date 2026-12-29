package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

const (
	statisticsFreshFor     = 5 * time.Minute
	statisticsRetainFor    = 30 * time.Minute
	statisticsQueryTimeout = 5 * time.Second
	statisticsLockTTL      = 15 * time.Second
	statisticsTimezone     = "Asia/Tehran"
)

type AdminStatisticsService struct {
	repo  domainDB.AdminStatisticsRepository
	cache cache.AdminStatisticsCache
	sf    singleflight.Group
}

func NewAdminStatisticsService(repo domainDB.AdminStatisticsRepository, cache cache.AdminStatisticsCache) *AdminStatisticsService {
	return &AdminStatisticsService{repo: repo, cache: cache}
}

type adminStatisticsSnapshot struct {
	CalculatedAt time.Time       `json:"calculated_at"`
	Statistics   json.RawMessage `json:"statistics"`
}

type adminPerformance struct {
	domainDB.AdminPerformance
	Period      string     `json:"period"`
	From        *time.Time `json:"from"`
	Until       time.Time  `json:"until"`
	Bucket      string     `json:"bucket"`
	Timezone    string     `json:"timezone"`
	PaymentMode string     `json:"payment_mode"`
}

func (s *AdminStatisticsService) Performance(ctx context.Context, period string) (json.RawMessage, error) {
	bucket := "day"
	var days int
	switch period {
	case "week":
		days = 7
	case "month":
		days = 30
	case "year":
		days, bucket = 365, "month"
	case "all":
		bucket = "month"
	default:
		return nil, exception.ErrBadRequest
	}
	return s.snapshot(ctx, "performance:"+period, func(ctx context.Context, now time.Time) (any, error) {
		var start time.Time
		var from *time.Time
		if days > 0 {
			start = now.Add(-time.Duration(days) * 24 * time.Hour)
			from = &start
		}
		performance, err := s.repo.Performance(ctx, start, now, bucket, statisticsTimezone)
		return adminPerformance{
			AdminPerformance: performance, Period: period, From: from,
			Until: now, Bucket: bucket, Timezone: statisticsTimezone, PaymentMode: "MOCK",
		}, err
	})
}

func (s *AdminStatisticsService) Overview(ctx context.Context) (json.RawMessage, error) {
	return s.snapshot(ctx, "overview", func(ctx context.Context, now time.Time) (any, error) {
		return s.repo.Overview(ctx, now)
	})
}

func (s *AdminStatisticsService) Rankings(ctx context.Context) (json.RawMessage, error) {
	return s.snapshot(ctx, "rankings", func(ctx context.Context, _ time.Time) (any, error) {
		return s.repo.Rankings(ctx)
	})
}

func (s *AdminStatisticsService) snapshot(ctx context.Context, key string, load func(context.Context, time.Time) (any, error)) (json.RawMessage, error) {
	cached, err := s.cache.Get(ctx, key)
	if err != nil {
		return nil, exception.Wrap(exception.ErrAdminStatisticsUnavailable, err)
	}
	var previous adminStatisticsSnapshot
	if json.Unmarshal(cached, &previous) != nil || len(previous.Statistics) == 0 || time.Since(previous.CalculatedAt) >= statisticsRetainFor {
		cached = nil
	}
	if cached != nil && time.Since(previous.CalculatedAt) < statisticsFreshFor {
		domainlogger.FromContext(ctx).Debug(ctx, "admin statistics served from cache",
			domainlogger.String("event", "admin.statistics.cache_hit"), domainlogger.String("snapshot", key))
		return cached, nil
	}

	sfCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), statisticsQueryTimeout+2*time.Second)
	defer cancel()

	val, err, _ := s.sf.Do(key, func() (any, error) {
		return s.refreshSnapshot(sfCtx, key, cached, load)
	})
	if err != nil {
		return nil, err
	}
	res, _ := val.(json.RawMessage)
	return res, nil
}

func (s *AdminStatisticsService) refreshSnapshot(ctx context.Context, key string, cached []byte, load func(context.Context, time.Time) (any, error)) (json.RawMessage, error) {
	var previous adminStatisticsSnapshot
	log := domainlogger.FromContext(ctx).With(domainlogger.String("snapshot", key))
	owner := uuid.NewString()
	acquired, err := s.cache.Acquire(ctx, key, owner, statisticsLockTTL)
	if err != nil || !acquired {
		if err != nil {
			log.Warn(ctx, "admin statistics refresh lease unavailable", domainlogger.String("event", "admin.statistics.lock_failed"),
				domainlogger.Bool("using_stale_cache", cached != nil), domainlogger.Error(err))
		} else {
			log.Debug(ctx, "admin statistics refresh already in progress", domainlogger.String("event", "admin.statistics.refresh_busy"),
				domainlogger.Bool("using_stale_cache", cached != nil))
		}
		if cached != nil {
			return cached, nil
		}
		return nil, exception.Wrap(exception.ErrAdminStatisticsUnavailable, err)
	}
	var refreshFailed bool
	defer func() {
		if refreshFailed {
			return // Let the lease expire before retrying an expensive failed refresh.
		}
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		s.cache.Release(unlockCtx, key, owner)
	}()

	// A concurrent request may have finished refreshing between Get and Acquire.
	if latest, err := s.cache.Get(ctx, key); err != nil {
		log.Warn(ctx, "admin statistics cache read failed", domainlogger.String("event", "admin.statistics.cache_read_failed"),
			domainlogger.Bool("using_stale_cache", cached != nil), domainlogger.Error(err))
		if cached != nil {
			return cached, nil
		}
		return nil, exception.Wrap(exception.ErrAdminStatisticsUnavailable, err)
	} else if len(latest) > 0 && json.Unmarshal(latest, &previous) == nil &&
		len(previous.Statistics) > 0 && time.Since(previous.CalculatedAt) < statisticsFreshFor {
		return latest, nil
	}

	now := time.Now().UTC()
	queryCtx, cancel := context.WithTimeout(ctx, statisticsQueryTimeout)
	defer cancel()
	statistics, err := load(queryCtx, now)
	if err == nil {
		var data []byte
		data, err = json.Marshal(statistics)
		if err == nil {
			data, err = json.Marshal(adminStatisticsSnapshot{CalculatedAt: now, Statistics: data})
		}
		if err == nil {
			err = s.cache.Set(queryCtx, key, data, statisticsRetainFor)
		}
		if err == nil {
			log.Info(ctx, "admin statistics snapshot refreshed", domainlogger.String("event", "admin.statistics.refreshed"),
				domainlogger.Int64("duration_ms", time.Since(now).Milliseconds()))
			return data, nil
		}
	}
	refreshFailed = true
	log.Warn(ctx, "admin statistics refresh failed", domainlogger.String("event", "admin.statistics.refresh_failed"),
		domainlogger.Bool("using_stale_cache", cached != nil), domainlogger.Error(err))
	if cached != nil {
		return cached, nil
	}
	return nil, exception.Wrap(exception.ErrAdminStatisticsUnavailable, err)
}
