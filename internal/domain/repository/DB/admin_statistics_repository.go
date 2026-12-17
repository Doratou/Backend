package DB

import (
	"context"
	"time"
)

type AdminStatisticsRepository interface {
	Performance(ctx context.Context, start, end time.Time, bucket, timezone string) (AdminPerformance, error)
	Overview(ctx context.Context, now time.Time) (AdminOverview, error)
	Rankings(ctx context.Context) (AdminRankings, error)
}

type AdminPerformance struct {
	NewUsers            int64            `json:"new_users"`
	NewGroups           int64            `json:"new_groups"`
	TokensSold          int64            `json:"tokens_sold"`
	PurchaseAmountToman int64            `json:"purchase_amount_toman"`
	PremiumTokensSpent  int64            `json:"premium_tokens_spent"`
	UserGrowth          []AdminGrowthRow `json:"user_growth" gorm:"-"`
}

type AdminGrowthRow struct {
	Day   string `gorm:"column:day" json:"date"`
	Count int64  `json:"count"`
}

type AdminOverview struct {
	Users   AdminUserStatistics   `json:"users"`
	Groups  AdminGroupStatistics  `json:"groups"`
	Tools   AdminToolStatistics   `json:"tools"`
	Wallets AdminWalletStatistics `json:"wallets"`
	Reports AdminReportStatistics `json:"reports"`
}

type AdminUserStatistics struct {
	Total              int64 `json:"total"`
	LoggedInLast30Days int64 `gorm:"column:logged_in_last_30_days" json:"logged_in_last_30_days"`
	TokenBuyers        int64 `json:"token_buyers"`
	WithoutGroup       int64 `json:"without_group"`
	Blocked            int64 `json:"blocked"`
	CompleteProfiles   int64 `json:"complete_profiles"`
}

type AdminGroupStatistics struct {
	Total                 int64    `json:"total"`
	Active                int64    `json:"active"`
	Settling              int64    `json:"settling"`
	Archived              int64    `json:"archived"`
	Premium               int64    `json:"premium"`
	Regular               int64    `json:"regular"`
	AverageMembers        float64  `json:"average_members"`
	AverageLifetimeDays   *float64 `json:"average_lifetime_days"`
	AverageExpenseToman   float64  `json:"average_expense_toman"`
	AverageStorageBytes   float64  `json:"average_storage_bytes"`
	InactiveLastSevenDays int64    `json:"inactive_last_seven_days"`
}

type AdminToolStatistics struct {
	AverageExpenses   float64 `json:"average_expenses"`
	AverageReceipts   float64 `json:"average_receipts"`
	AveragePolls      float64 `json:"average_polls"`
	AverageLuckyDraws float64 `json:"average_lucky_draws"`
}

type AdminWalletStatistics struct {
	RemainingTokens            int64                        `json:"remaining_tokens"`
	AveragePremiumMembers      *float64                     `json:"average_premium_members"`
	AveragePremiumDays         *float64                     `json:"average_premium_days"`
	AveragePremiumStorageBytes *float64                     `json:"average_premium_storage_bytes"`
	BestSellingPackage         *AdminTokenPackageStatistics `json:"best_selling_package" gorm:"-"`
}

type AdminTokenPackageStatistics struct {
	PackageID   string `json:"package_id"`
	TokenAmount int64  `json:"token_amount"`
	Sales       int64  `json:"sales"`
}

type AdminReportStatistics struct {
	Open                 int64    `json:"open"`
	AverageResponseHours *float64 `json:"average_response_hours"`
}

type AdminRankings struct {
	TokenBuyers  []AdminRankRow `json:"token_buyers"`
	GroupSizes   []AdminRankRow `json:"group_sizes"`
	PremiumSpend []AdminRankRow `json:"premium_spend"`
	GroupStorage []AdminRankRow `json:"group_storage"`
	LongestTrips []AdminRankRow `json:"longest_trips"`
}

type AdminRankRow struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Value int64  `json:"value"`
}
