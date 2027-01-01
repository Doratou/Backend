package DB

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/finance"
)

// BadgeProgressResult captures the outcome of an idempotent atomic badge progress update.
type BadgeProgressResult struct {
	Recorded      bool
	UserID        int64
	BadgeKey      enum.BadgeKey
	OldTier       enum.BadgeTier
	NewTier       enum.BadgeTier
	Upgraded      bool
	ProgressCount int64
	UpgradedAt    time.Time
}

// GroupAwardRow holds a persisted group award joined with recipient profile metadata.
type GroupAwardRow struct {
	Award              entity.GroupAward
	MemberStatus       enum.GroupMemberStatus
	UserName           string
	AvatarAttachmentID *int64
	AvatarObjectKey    *string
}

// GroupAwardMemberInput describes an active group member at group close time.
type GroupAwardMemberInput struct {
	MemberID int64
	UserID   int64
	JoinedAt time.Time
}

// GroupAwardExpenseSummary aggregates expense payer activity for a member in a group.
type GroupAwardExpenseSummary struct {
	MemberID         int64
	ExpenseCount     int64
	ReceiptCount     int64
	TotalAmountToman int64
	LastExpenseAt    time.Time
}

// GroupAwardShareSummary aggregates expense share participation for a member in a group.
type GroupAwardShareSummary struct {
	MemberID        int64
	ShareCount      int64
	TotalShareToman int64
}

// GroupAwardSettlementSummary aggregates outgoing confirmed settlements for a member in a group.
type GroupAwardSettlementSummary struct {
	MemberID         int64
	SuccessCount     int64
	TotalAmountToman int64
	LastConfirmedAt  time.Time
}

// GroupAwardChecklistSummary aggregates claimed group checklist items for a member.
type GroupAwardChecklistSummary struct {
	MemberID      int64
	ClaimedCount  int64
	LastUpdatedAt time.Time
}

// GroupAwardGallerySummary aggregates uploaded gallery images for a member.
type GroupAwardGallerySummary struct {
	MemberID      int64
	ImageCount    int64
	LastCreatedAt time.Time
}

// GroupAwardPollSummary aggregates poll creations and distinct voted polls for a member.
type GroupAwardPollSummary struct {
	MemberID       int64
	CreatedCount   int64
	VotedPollCount int64
	LastActivityAt time.Time
}

// GroupAwardLuckyDrawSummary aggregates lucky draw wins for a member.
type GroupAwardLuckyDrawSummary struct {
	MemberID   int64
	WinCount   int64
	LastDrawAt time.Time
}

// GroupAwardCalculationInput bundles all consistent repository data needed to evaluate awards for a CLOSED group.
type GroupAwardCalculationInput struct {
	GroupID           int64
	GroupCreatedAt    time.Time
	ActiveMembers     []GroupAwardMemberInput
	Expenses          []GroupAwardExpenseSummary
	ExpenseTotalCount int64
	Shares            []GroupAwardShareSummary
	Settlements       []GroupAwardSettlementSummary
	Checklists        []GroupAwardChecklistSummary
	GalleryImages     []GroupAwardGallerySummary
	Polls             []GroupAwardPollSummary
	PollTotalCount    int64
	LuckyDraws        []GroupAwardLuckyDrawSummary
	LuckyDrawTotal    int64
	LedgerData        *finance.BalanceData
}

// BadgeRepository persists permanent user badge progression and per-group closing awards.
type BadgeRepository interface {
	RecordProgress(ctx context.Context, userID int64, badgeKey enum.BadgeKey, sourceType enum.BadgeSourceType, sourceID int64) (BadgeProgressResult, error)
	ListUserBadges(ctx context.Context, userID int64) ([]entity.UserBadge, error)

	AcquireGroupAwardsLock(ctx context.Context, groupID int64) error
	ListGroupAwards(ctx context.Context, groupID int64) ([]GroupAwardRow, error)
	LoadGroupAwardCalculationInput(ctx context.Context, groupID int64) (*GroupAwardCalculationInput, error)
	SaveGroupAwards(ctx context.Context, awards []entity.GroupAward) error
}
