package handler

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandler) OnBadgeTierUpgraded(ctx context.Context, ev event.BadgeTierUpgraded) error {
	if ev.UserID <= 0 || !ev.BadgeKey.IsValid() || !ev.NewTier.IsValid() || ev.NewTier == enum.BadgeTierNone {
		return nil
	}
	def, _ := entity.FindBadgeDefinition(ev.BadgeKey)
	return h.notifSvc.DispatchToUser(ctx, ev.UserID, nil, nil, payload.NotificationEventBadgeTierUpgraded, payload.BadgeTierUpgradedData{
		BadgeKey:      string(ev.BadgeKey),
		BadgeTitleFA:  def.TitleFA,
		OldTier:       string(ev.OldTier),
		NewTier:       string(ev.NewTier),
		ProgressCount: ev.ProgressCount,
		UpgradedAt:    ev.OccurredAt(),
	})
}
