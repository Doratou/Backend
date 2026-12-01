package dto

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

type GroupPremiumQuoteRequest struct {
	MemberLimit     *int64 `json:"member_limit" binding:"omitempty,gte=1,lte=2147483647"`
	ExtraDays       int64  `json:"extra_days" binding:"gte=0,lte=36500"`
	ExtraStorageGiB int64  `json:"extra_storage_gib" binding:"gte=0,lte=2147483647"`
	ExtraHamyarUses int64  `json:"extra_hamyar_uses" binding:"gte=0,lte=2147483647"`
}

type GroupPremiumPurchaseRequest struct {
	QuoteID string `json:"quote_id" binding:"required,uuid"`
}

type GroupPlanResponse struct {
	GroupID                     int64            `json:"group_id"`
	Status                      enum.GroupStatus `json:"status"`
	Plan                        enum.GroupPlan   `json:"plan"`
	PremiumUntil                *time.Time       `json:"premium_until"`
	SettlementDeadlineAt        *time.Time       `json:"settlement_deadline_at"`
	ActiveMembers               int64            `json:"active_members"`
	MemberLimit                 int64            `json:"member_limit"`
	StorageLimitBytes           int64            `json:"storage_limit_bytes"`
	StorageUsedBytes            int64            `json:"storage_used_bytes"`
	SettlementReceiptLimitBytes int64            `json:"settlement_receipt_limit_bytes"`
	SettlementReceiptUsedBytes  int64            `json:"settlement_receipt_used_bytes"`
	HamyarUsesRemaining         int64            `json:"hamyar_uses_remaining"`
	CanManage                   bool             `json:"can_manage"`
}

type GroupPremiumQuoteResponse struct {
	QuoteID               string            `json:"quote_id"`
	ExpiresAt             time.Time         `json:"expires_at"`
	PriceTokens           int64             `json:"price_tokens"`
	CapacityTenthsOfToken int64             `json:"capacity_tenths_of_token"`
	StorageTokens         int64             `json:"storage_tokens"`
	HamyarTokens          int64             `json:"hamyar_tokens"`
	ResultingPlan         GroupPlanResponse `json:"resulting_plan"`
}

type GroupPremiumPurchaseResponse struct {
	Plan              GroupPlanResponse         `json:"plan"`
	WalletTransaction WalletTransactionResponse `json:"wallet_transaction"`
}
