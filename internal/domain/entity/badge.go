package entity

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

// UserBadge stores a user's cumulative progress and current earned tier for a permanent badge.
type UserBadge struct {
	ID             int64          `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID         int64          `gorm:"column:user_id;not null;uniqueIndex:uq_user_badges_user_key" json:"user_id"`
	BadgeKey       enum.BadgeKey  `gorm:"column:badge_key;type:badge_key;not null;uniqueIndex:uq_user_badges_user_key" json:"badge_key"`
	CurrentTier    enum.BadgeTier `gorm:"column:current_tier;type:badge_tier;not null;default:'NONE'" json:"current_tier"`
	ProgressCount  int64          `gorm:"column:progress_count;not null;default:0" json:"progress_count"`
	FirstEarnedAt  *time.Time     `gorm:"column:first_earned_at" json:"first_earned_at,omitempty"`
	TierUpgradedAt *time.Time     `gorm:"column:tier_upgraded_at" json:"tier_upgraded_at,omitempty"`
	CreatedAt      time.Time      `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt      time.Time      `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP" json:"updated_at"`
}

func (UserBadge) TableName() string { return "user_badges" }

// BadgeProgressEvent guarantees system-level idempotency when counting badge progress.
type BadgeProgressEvent struct {
	ID         int64                `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     int64                `gorm:"column:user_id;not null" json:"user_id"`
	BadgeKey   enum.BadgeKey        `gorm:"column:badge_key;type:badge_key;not null" json:"badge_key"`
	SourceType enum.BadgeSourceType `gorm:"column:source_type;type:badge_source_type;not null" json:"source_type"`
	SourceID   int64                `gorm:"column:source_id;not null" json:"source_id"`
	CreatedAt  time.Time            `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP" json:"created_at"`
}

func (BadgeProgressEvent) TableName() string { return "badge_progress_events" }

// GroupAward stores a single winning member title awarded when a group transitions to CLOSED.
type GroupAward struct {
	ID          int64              `gorm:"primaryKey;autoIncrement" json:"id"`
	GroupID     int64              `gorm:"column:group_id;not null" json:"group_id"`
	MemberID    int64              `gorm:"column:member_id;not null" json:"member_id"`
	UserID      int64              `gorm:"column:user_id;not null" json:"user_id"`
	AwardKey    enum.GroupAwardKey `gorm:"column:award_key;type:group_award_key;not null" json:"award_key"`
	MetricValue int64              `gorm:"column:metric_value;not null" json:"metric_value"`
	AwardedAt   time.Time          `gorm:"column:awarded_at;not null;default:CURRENT_TIMESTAMP" json:"awarded_at"`
}

func (GroupAward) TableName() string { return "group_awards" }

// BadgeTierThresholds holds the exponential milestone counts required for each badge tier.
type BadgeTierThresholds struct {
	Bronze  int64 `json:"bronze"`
	Silver  int64 `json:"silver"`
	Gold    int64 `json:"gold"`
	Diamond int64 `json:"diamond"`
}

// BadgeDefinition holds domain-owned metadata and tier thresholds for a permanent badge.
type BadgeDefinition struct {
	Key        enum.BadgeKey       `json:"key"`
	TitleFA    string              `json:"title_fa"`
	CriteriaFA string              `json:"criteria_fa"`
	Thresholds BadgeTierThresholds `json:"thresholds"`
}

// GroupAwardDefinition holds domain-owned metadata for a per-group closing award.
type GroupAwardDefinition struct {
	Key                  enum.GroupAwardKey `json:"key"`
	TitleFA              string             `json:"title_fa"`
	CriteriaFA           string             `json:"criteria_fa"`
	MinimumEligibilityFA string             `json:"minimum_eligibility_fa"`
}

var badgeDefinitions = []BadgeDefinition{
	{
		Key:        enum.BadgeKeyGroupRegular,
		TitleFA:    "پایه‌ثابت",
		CriteriaFA: "اکیپ‌های به‌پایان‌رسیده (CLOSED) که کاربر عضوش بوده",
		Thresholds: BadgeTierThresholds{Bronze: 10, Silver: 35, Gold: 150, Diamond: 750},
	},
	{
		Key:        enum.BadgeKeyGroupManager,
		TitleFA:    "مدیر",
		CriteriaFA: "اکیپ‌های به‌پایان‌رسیده (CLOSED) که کاربر سازنده‌ش بوده",
		Thresholds: BadgeTierThresholds{Bronze: 6, Silver: 20, Gold: 80, Diamond: 400},
	},
	{
		Key:        enum.BadgeKeyFastSettler,
		TitleFA:    "خوش‌حساب",
		CriteriaFA: "تسویه‌هایی که زیر ۲۴ ساعت پرداخت و تایید (SUCCESS) شدن",
		Thresholds: BadgeTierThresholds{Bronze: 25, Silver: 90, Gold: 360, Diamond: 1800},
	},
	{
		Key:        enum.BadgeKeyExpenseLogger,
		TitleFA:    "دونگ‌نویس",
		CriteriaFA: "هزینه‌های ثبت‌شده توسط کاربر",
		Thresholds: BadgeTierThresholds{Bronze: 100, Silver: 400, Gold: 2000, Diamond: 13000},
	},
	{
		Key:        enum.BadgeKeyChecklistHelper,
		TitleFA:    "تدارکات‌چی",
		CriteriaFA: "آیتم‌های چک‌لیست گروهی که کاربر برداشته",
		Thresholds: BadgeTierThresholds{Bronze: 35, Silver: 130, Gold: 650, Diamond: 3600},
	},
	{
		Key:        enum.BadgeKeyGalleryPhotographer,
		TitleFA:    "پاپاراتزی",
		CriteriaFA: "عکس‌های آپلودشده در گالری اکیپ‌ها",
		Thresholds: BadgeTierThresholds{Bronze: 100, Silver: 400, Gold: 2000, Diamond: 12000},
	},
	{
		Key:        enum.BadgeKeyPollParticipant,
		TitleFA:    "مردمی",
		CriteriaFA: "نظرسنجی‌هایی که کاربر توش رأی داده یا ساخته",
		Thresholds: BadgeTierThresholds{Bronze: 50, Silver: 200, Gold: 900, Diamond: 5500},
	},
	{
		Key:        enum.BadgeKeySocialConnector,
		TitleFA:    "رفیقِ رفیق‌ها",
		CriteriaFA: "دوستی‌های تاییدشده در دوراتو",
		Thresholds: BadgeTierThresholds{Bronze: 40, Silver: 140, Gold: 600, Diamond: 3000},
	},
	{
		Key:        enum.BadgeKeyLuckyWinner,
		TitleFA:    "خوش‌شانس",
		CriteriaFA: "برد در قرعه‌کشی‌های اکیپ",
		Thresholds: BadgeTierThresholds{Bronze: 15, Silver: 50, Gold: 220, Diamond: 1200},
	},
}

var badgeDefinitionsByKey = func() map[enum.BadgeKey]BadgeDefinition {
	m := make(map[enum.BadgeKey]BadgeDefinition, len(badgeDefinitions))
	for _, def := range badgeDefinitions {
		m[def.Key] = def
	}
	return m
}()

var groupAwardDefinitions = []GroupAwardDefinition{
	{
		Key:                  enum.GroupAwardKeySponsor,
		TitleFA:              "مادرخرجِ اکیپ",
		CriteriaFA:           "بیشترین مجموع مبلغ پرداخت‌شده به عنوان پرداخت‌کننده هزینه",
		MinimumEligibilityFA: "حداقل ۲ هزینه در اکیپ ثبت شده باشه",
	},
	{
		Key:                  enum.GroupAwardKeyFastSettler,
		TitleFA:              "خوش‌حساب",
		CriteriaFA:           "اولین نفری که تمام بدهی‌های خودش رو کامل تسویه کرده",
		MinimumEligibilityFA: "حداقل ۱ بدهکار و تسویه موفق وجود داشته باشه",
	},
	{
		Key:                  enum.GroupAwardKeyAccountant,
		TitleFA:              "حسابدار",
		CriteriaFA:           "بیشترین تعداد هزینه ثبت‌شده (ترجیحاً با رسید)",
		MinimumEligibilityFA: "حداقل ۳ هزینه توسط برنده ثبت شده باشه",
	},
	{
		Key:                  enum.GroupAwardKeyAllRounder,
		TitleFA:              "همه‌کاره‌ی اکیپ",
		CriteriaFA:           "بیشترین آیتم چک‌لیست گروهی برداشته‌شده",
		MinimumEligibilityFA: "حداقل ۲ آیتم توسط برنده انجام شده باشه",
	},
	{
		Key:                  enum.GroupAwardKeyPhotographer,
		TitleFA:              "عکاس‌باشیِ سفر",
		CriteriaFA:           "بیشترین تعداد عکس آپلودشده در گالری اکیپ",
		MinimumEligibilityFA: "حداقل ۵ عکس آپلود کرده باشه",
	},
	{
		Key:                  enum.GroupAwardKeyDemocrat,
		TitleFA:              "دموکراتِ اکیپ",
		CriteriaFA:           "بیشترین مشارکت در نظرسنجی‌ها (ساخت + رأی)",
		MinimumEligibilityFA: "حداقل ۲ نظرسنجی در اکیپ بوده باشه",
	},
	{
		Key:                  enum.GroupAwardKeyLuckyOne,
		TitleFA:              "خوش‌شانسِ اکیپ",
		CriteriaFA:           "بیشترین تعداد برد در قرعه‌کشی‌های این اکیپ",
		MinimumEligibilityFA: "حداقل ۱ قرعه‌کشی انجام شده باشه",
	},
	{
		Key:                  enum.GroupAwardKeySpecialGuest,
		TitleFA:              "مهمونِ ویژه",
		CriteriaFA:           "کمترین مبلغ پرداخت مستقیم بین اعضای فعال (به شرط تسویه کامل و مشارکت در هزینه)",
		MinimumEligibilityFA: "اکیپ حداقل ۳ عضو فعال و ۲ هزینه داشته باشه",
	},
}

var groupAwardDefinitionsByKey = func() map[enum.GroupAwardKey]GroupAwardDefinition {
	m := make(map[enum.GroupAwardKey]GroupAwardDefinition, len(groupAwardDefinitions))
	for _, def := range groupAwardDefinitions {
		m[def.Key] = def
	}
	return m
}()

// BadgeCatalogDefinitions returns a copy of all permanent badge definitions in display order.
func BadgeCatalogDefinitions() []BadgeDefinition {
	out := make([]BadgeDefinition, len(badgeDefinitions))
	copy(out, badgeDefinitions)
	return out
}

// FindBadgeDefinition returns the definition for key when defined.
func FindBadgeDefinition(key enum.BadgeKey) (BadgeDefinition, bool) {
	def, ok := badgeDefinitionsByKey[key]
	return def, ok
}

// GroupAwardCatalogDefinitions returns a copy of all per-group closing award definitions in display order.
func GroupAwardCatalogDefinitions() []GroupAwardDefinition {
	out := make([]GroupAwardDefinition, len(groupAwardDefinitions))
	copy(out, groupAwardDefinitions)
	return out
}

// FindGroupAwardDefinition returns the definition for key when defined.
func FindGroupAwardDefinition(key enum.GroupAwardKey) (GroupAwardDefinition, bool) {
	def, ok := groupAwardDefinitionsByKey[key]
	return def, ok
}

// EvaluateBadgeTier computes the highest earned tier for key given progressCount.
func EvaluateBadgeTier(key enum.BadgeKey, progressCount int64) enum.BadgeTier {
	def, ok := badgeDefinitionsByKey[key]
	if !ok || progressCount <= 0 {
		return enum.BadgeTierNone
	}
	switch {
	case progressCount >= def.Thresholds.Diamond:
		return enum.BadgeTierDiamond
	case progressCount >= def.Thresholds.Gold:
		return enum.BadgeTierGold
	case progressCount >= def.Thresholds.Silver:
		return enum.BadgeTierSilver
	case progressCount >= def.Thresholds.Bronze:
		return enum.BadgeTierBronze
	default:
		return enum.BadgeTierNone
	}
}

// NextBadgeTier returns the next tier and its threshold after current, or false if already DIAMOND or invalid.
func NextBadgeTier(key enum.BadgeKey, current enum.BadgeTier) (enum.BadgeTier, int64, bool) {
	def, ok := badgeDefinitionsByKey[key]
	if !ok {
		return "", 0, false
	}
	switch current {
	case enum.BadgeTierNone:
		return enum.BadgeTierBronze, def.Thresholds.Bronze, true
	case enum.BadgeTierBronze:
		return enum.BadgeTierSilver, def.Thresholds.Silver, true
	case enum.BadgeTierSilver:
		return enum.BadgeTierGold, def.Thresholds.Gold, true
	case enum.BadgeTierGold:
		return enum.BadgeTierDiamond, def.Thresholds.Diamond, true
	default:
		return "", 0, false
	}
}
