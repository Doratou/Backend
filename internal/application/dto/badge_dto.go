package dto

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

// BadgeThresholdsDTO exposes milestone thresholds for a permanent badge.
type BadgeThresholdsDTO struct {
	Bronze  int64 `json:"bronze"`
	Silver  int64 `json:"silver"`
	Gold    int64 `json:"gold"`
	Diamond int64 `json:"diamond"`
}

// BadgeCatalogItemResponse describes a single permanent badge in the catalog.
type BadgeCatalogItemResponse struct {
	Key        enum.BadgeKey      `json:"key"`
	TitleFA    string             `json:"title_fa"`
	CriteriaFA string             `json:"criteria_fa"`
	Thresholds BadgeThresholdsDTO `json:"thresholds"`
}

// GroupAwardCatalogItemResponse describes a single per-group closing award in the catalog.
type GroupAwardCatalogItemResponse struct {
	Key                  enum.GroupAwardKey `json:"key"`
	TitleFA              string             `json:"title_fa"`
	CriteriaFA           string             `json:"criteria_fa"`
	MinimumEligibilityFA string             `json:"minimum_eligibility_fa"`
}

// BadgeCatalogResponse returns all permanent badges and per-group closing awards defined by the domain.
type BadgeCatalogResponse struct {
	Badges      []BadgeCatalogItemResponse      `json:"badges"`
	GroupAwards []GroupAwardCatalogItemResponse `json:"group_awards"`
}

// UserBadgeProgressResponse describes a user's progress and earned tier for one permanent badge.
type UserBadgeProgressResponse struct {
	BadgeKey        enum.BadgeKey      `json:"badge_key"`
	TitleFA         string             `json:"title_fa"`
	CriteriaFA      string             `json:"criteria_fa"`
	CurrentTier     enum.BadgeTier     `json:"current_tier"`
	ProgressCount   int64              `json:"progress_count"`
	Thresholds      BadgeThresholdsDTO `json:"thresholds"`
	NextTier        *enum.BadgeTier    `json:"next_tier"`
	NextThreshold   *int64             `json:"next_threshold"`
	RemainingToNext int64              `json:"remaining_to_next"`
	ProgressPercent float64            `json:"progress_percent"`
	FirstEarnedAt   *time.Time         `json:"first_earned_at,omitempty"`
	TierUpgradedAt  *time.Time         `json:"tier_upgraded_at,omitempty"`
	UpdatedAt       *time.Time         `json:"updated_at,omitempty"`
}

// UserBadgesResponse summarizes a user's permanent badge collection.
type UserBadgesResponse struct {
	UserID      int64                       `json:"user_id"`
	EarnedCount int                         `json:"earned_count"`
	TotalCount  int                         `json:"total_count"`
	Badges      []UserBadgeProgressResponse `json:"badges"`
}

// GroupAwardWinnerResponse describes one awarded closing title in a closed group.
type GroupAwardWinnerResponse struct {
	AwardKey           enum.GroupAwardKey `json:"award_key"`
	TitleFA            string             `json:"title_fa"`
	CriteriaFA         string             `json:"criteria_fa"`
	MemberID           int64              `json:"member_id"`
	UserID             int64              `json:"user_id"`
	Name               string             `json:"name"`
	AvatarAttachmentID *int64             `json:"avatar_attachment_id"`
	AvatarURL          *string            `json:"avatar_url"`
	MetricValue        int64              `json:"metric_value"`
	AwardedAt          time.Time          `json:"awarded_at"`
}

// GroupAwardsResponse returns all closing awards earned in a CLOSED group.
type GroupAwardsResponse struct {
	GroupID    int64                      `json:"group_id"`
	GroupTitle string                     `json:"group_title"`
	ClosedAt   *time.Time                 `json:"closed_at,omitempty"`
	Awards     []GroupAwardWinnerResponse `json:"awards"`
}
