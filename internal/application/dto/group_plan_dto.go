package dto

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

type GroupPremiumQuoteRequest struct {
	MemberLimit     *int64 `json:"member_limit"`
	ExtraDays       int64  `json:"extra_days"`
	ExtraStorageMiB int64  `json:"extra_storage_mib"`
	ExtraStorageGiB int64  `json:"extra_storage_gib"`
	ExtraHamyarUses int64  `json:"extra_hamyar_uses"`
}

type GroupPremiumPurchaseRequest struct {
	QuoteID string `json:"quote_id" binding:"required,uuid"`
}

type GroupPlanResponse struct {
	GroupID                     int64            `json:"group_id"`
	OwnerUserID                 int64            `json:"owner_user_id"`
	Status                      enum.GroupStatus `json:"status"`
	Plan                        enum.GroupPlan   `json:"plan"`
	PremiumUntil                *time.Time       `json:"premium_until"`
	PremiumStartedAt            *time.Time       `json:"premium_started_at"`
	PremiumTotalDays            int64            `json:"premium_total_days"`
	PremiumRemainingDays        int64            `json:"premium_remaining_days"`
	SettlementDeadlineAt        *time.Time       `json:"settlement_deadline_at"`
	ActiveMembers               int64            `json:"active_members"`
	MemberLimit                 int64            `json:"member_limit"`
	StorageLimitBytes           int64            `json:"storage_limit_bytes"`
	StorageBaseBytes            int64            `json:"storage_base_bytes"`
	StoragePurchasedBytes       int64            `json:"storage_purchased_bytes"`
	StorageUsedBytes            int64            `json:"storage_used_bytes"`
	SettlementReceiptLimitBytes int64            `json:"settlement_receipt_limit_bytes"`
	SettlementReceiptUsedBytes  int64            `json:"settlement_receipt_used_bytes"`
	HamyarUsesRemaining         int64            `json:"hamyar_uses_remaining"`
	HamyarUsesTotal             int64            `json:"hamyar_uses_total"`
	CanUseHamyar                bool             `json:"can_use_hamyar"`
	CanManage                   bool             `json:"can_manage"`
}

type GroupPremiumQuoteResponse struct {
	QuoteID               string              `json:"quote_id"`
	ExpiresAt             time.Time           `json:"expires_at"`
	PriceTokens           int64               `json:"price_tokens"`
	BaseTokens            int64               `json:"base_tokens"`
	CapacityTokens        int64               `json:"capacity_tokens"`
	CapacityTenthsOfToken int64               `json:"capacity_tenths_of_token"`
	StorageTokens         int64               `json:"storage_tokens"`
	HamyarTokens          int64               `json:"hamyar_tokens"`
	SubtotalTokens        int64               `json:"subtotal_tokens"`
	DiscountTokens        int64               `json:"discount_tokens"`
	TokenPriceToman       int64               `json:"token_price_toman"`
	AmountToman           int64               `json:"amount_toman"`
	WalletBalanceTokens   int64               `json:"wallet_balance_tokens"`
	WalletAfterTokens     *int64              `json:"wallet_after_tokens"`
	MissingTokens         int64               `json:"missing_tokens"`
	SharePreview          PremiumSharePreview `json:"share_preview"`
	ResultingPlan         GroupPlanResponse   `json:"resulting_plan"`
}

type GroupPremiumPurchaseResponse struct {
	Plan              GroupPlanResponse            `json:"plan"`
	WalletTransaction WalletTransactionResponse    `json:"wallet_transaction"`
	Payment           *GroupPremiumPaymentResponse `json:"payment,omitempty"`
}

type GroupPremiumPaymentResponse struct {
	ID                int64                        `json:"id"`
	Kind              enum.GroupPremiumPaymentKind `json:"kind"`
	PayerUserID       int64                        `json:"payer_user_id"`
	PayerName         string                       `json:"payer_name"`
	PurchasedAt       time.Time                    `json:"purchased_at"`
	PaidTokens        int64                        `json:"paid_tokens"`
	TokenPriceToman   *int64                       `json:"token_price_toman"`
	AmountToman       *int64                       `json:"amount_toman"`
	AddedMembers      int64                        `json:"added_members"`
	ExtraDays         int64                        `json:"extra_days"`
	AddedStorageBytes int64                        `json:"added_storage_bytes"`
	AddedHamyarUses   int64                        `json:"added_hamyar_uses"`
	ShareStatus       enum.GroupPremiumShareStatus `json:"share_status"`
	ExpenseID         *int64                       `json:"expense_id"`
}

type PremiumSharePreview struct {
	Members       int64 `json:"member_count"`
	MinShareToman int64 `json:"min_share_toman"`
	MaxShareToman int64 `json:"max_share_toman"`
}

type GroupPremiumPaymentSummary struct {
	TotalTokens         int64               `json:"total_tokens"`
	UnsharedTokens      int64               `json:"unshared_tokens"`
	ShareableCount      int64               `json:"shareable_count"`
	UnpricedCount       int64               `json:"unpriced_count"`
	TotalPricedToman    int64               `json:"total_priced_toman"`
	UnsharedPricedToman int64               `json:"unshared_priced_toman"`
	ExpenseIDs          []int64             `json:"expense_ids"`
	CanShare            bool                `json:"can_share"`
	SharePreview        PremiumSharePreview `json:"share_preview"`
}

type GroupPremiumPaymentsResponse struct {
	Items      []GroupPremiumPaymentResponse `json:"items"`
	Pagination PaginationResponse            `json:"pagination"`
	Summary    GroupPremiumPaymentSummary    `json:"summary"`
}
