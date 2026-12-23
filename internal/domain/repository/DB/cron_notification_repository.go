package DB

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

// PremiumExpiringGroupCandidate holds an active premium group whose expiration claim has not yet fired for its current premium_until.
type PremiumExpiringGroupCandidate struct {
	GroupID          int64
	Title            string
	OwnerUserID      int64
	PremiumStartedAt time.Time
	PremiumUntil     time.Time
}

// DongReminderPair identifies a debtor-creditor user pair within a group.
type DongReminderPair struct {
	DebtorUserID   int64
	CreditorUserID int64
}

// CronNotificationRepository manages queries and persistence for scheduled notification jobs.
type CronNotificationRepository interface {
	ListPremiumExpiringCandidates(ctx context.Context, now time.Time, afterGroupID int64, limit int) ([]PremiumExpiringGroupCandidate, error)
	ListUsersEligibleForAppReview(ctx context.Context, cutoff time.Time, afterUserID int64, limit int) ([]*entity.User, error)
	ClaimNotification(ctx context.Context, claimType enum.NotificationCronClaimType, scopeID, userID int64, claimKey string, now time.Time) (bool, error)

	ListActiveDebtGroups(ctx context.Context, afterGroupID int64, limit int) ([]int64, error)
	LatestDebtorActivityAt(ctx context.Context, groupID int64) (map[int64]time.Time, error)
	ListDongReminderStates(ctx context.Context, groupID int64, lock bool) ([]entity.SettlementDongReminderState, error)
	UpsertDongReminderStates(ctx context.Context, states []entity.SettlementDongReminderState) error
	DeleteResolvedDongReminderStates(ctx context.Context, groupID int64, activePairs []DongReminderPair) error
}
