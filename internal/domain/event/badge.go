package event

import "github.com/Doratou/Backend/internal/domain/enum"

// BadgeTierUpgraded is raised post-commit after a user reaches a higher tier on a permanent badge.
type BadgeTierUpgraded struct {
	BaseEvent
	UserID        int64
	BadgeKey      enum.BadgeKey
	OldTier       enum.BadgeTier
	NewTier       enum.BadgeTier
	ProgressCount int64
}

func (BadgeTierUpgraded) EventType() EventType { return "badge.tier_upgraded" }
