package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type badgeLogging struct {
	adapter.BadgeService
	log domainlogger.Logger
}

// NewBadgeLoggingDecorator wraps a BadgeService with structured logging on state-changing operations.
func NewBadgeLoggingDecorator(next adapter.BadgeService, log domainlogger.Logger) adapter.BadgeService {
	return &badgeLogging{
		BadgeService: next,
		log:          domainlogger.OrNop(log).With(domainlogger.String("component", "badge.service")),
	}
}

func (s *badgeLogging) RecordProgress(ctx context.Context, userID int64, badgeKey enum.BadgeKey, sourceType enum.BadgeSourceType, sourceID int64) error {
	started := time.Now()
	err := s.BadgeService.RecordProgress(ctx, userID, badgeKey, sourceType, sourceID)
	if err == nil {
		s.log.Info(ctx, "operation completed",
			domainlogger.String("event", "badge.progress"),
			domainlogger.Int64("user_id", userID),
			domainlogger.String("badge_key", string(badgeKey)),
			domainlogger.String("source_type", string(sourceType)),
			domainlogger.Int64("source_id", sourceID),
			domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()),
		)
	}
	return err
}

func (s *badgeLogging) HandleGroupClosed(ctx context.Context, ev event.GroupClosed) error {
	started := time.Now()
	err := s.BadgeService.HandleGroupClosed(ctx, ev)
	if err == nil {
		s.log.Info(ctx, "operation completed",
			domainlogger.String("event", "badge.group_closed"),
			domainlogger.Int64("group_id", ev.GroupID),
			domainlogger.Int("member_count", len(ev.MemberUserIDs)),
			domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()),
		)
	}
	return err
}
