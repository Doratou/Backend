package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

// BadgeService coordinates permanent badge progression, per-group closing awards, and badge queries.
type BadgeService interface {
	RecordProgress(ctx context.Context, userID int64, badgeKey enum.BadgeKey, sourceType enum.BadgeSourceType, sourceID int64) error
	HandleGroupClosed(ctx context.Context, ev event.GroupClosed) error

	GetCatalog(ctx context.Context, callerUserID int64) (*dto.BadgeCatalogResponse, error)
	GetMyBadges(ctx context.Context, callerUserID int64) (*dto.UserBadgesResponse, error)
	GetUserBadges(ctx context.Context, callerUserID, targetUserID int64) (*dto.UserBadgesResponse, error)
	GetGroupAwards(ctx context.Context, callerUserID, groupID int64) (*dto.GroupAwardsResponse, error)
}
