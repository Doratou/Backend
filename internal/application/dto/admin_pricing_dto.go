package dto

import "time"

type PremiumTariffResponse struct {
	BaseTokens           int64 `json:"base_tokens"`
	SeatDayTokens        int64 `json:"seat_day_tokens"`
	StorageStepTokens    int64 `json:"storage_step_tokens"`
	HamyarTokens         int64 `json:"hamyar_tokens"`
	DiscountStartTokens  int64 `json:"discount_start_tokens"`
	DiscountFullAtTokens int64 `json:"discount_full_at_tokens"`
	MaxDiscountPercent   int64 `json:"max_discount_percent"`
}

type SavePremiumTariffRequest struct {
	BaseTokens           *int64 `json:"base_tokens" binding:"required"`
	SeatDayTokens        *int64 `json:"seat_day_tokens" binding:"required"`
	StorageStepTokens    *int64 `json:"storage_step_tokens" binding:"required"`
	HamyarTokens         *int64 `json:"hamyar_tokens" binding:"required"`
	DiscountStartTokens  *int64 `json:"discount_start_tokens" binding:"required"`
	DiscountFullAtTokens *int64 `json:"discount_full_at_tokens" binding:"required"`
	MaxDiscountPercent   *int64 `json:"max_discount_percent" binding:"required"`
}

type PricingAllowancesResponse struct {
	ProfileRewardTokens int64 `json:"profile_reward_tokens"`
	FreeStorageMiB      int64 `json:"free_storage_mib"`
	InitialHamyarUses   int64 `json:"initial_hamyar_uses"`
}

type SavePricingAllowancesRequest struct {
	ProfileRewardTokens *int64 `json:"profile_reward_tokens" binding:"required"`
	FreeStorageMiB      *int64 `json:"free_storage_mib" binding:"required"`
	InitialHamyarUses   *int64 `json:"initial_hamyar_uses" binding:"required"`
}

type AdminTokenPackageResponse struct {
	WalletPackageResponse
	IsActive bool `json:"is_active"`
}

type TokenPackageInput struct {
	ID              string `json:"id"`
	TokenAmount     int64  `json:"token_amount" binding:"required"`
	DiscountPercent *int64 `json:"discount_percent" binding:"required"`
	IsActive        *bool  `json:"is_active" binding:"required"`
	IsPopular       *bool  `json:"is_popular" binding:"required"`
}

type SaveTokenPackagesRequest struct {
	PackagesVersion int64               `json:"packages_version" binding:"required,gt=0"`
	Packages        []TokenPackageInput `json:"packages" binding:"required,dive"`
}

type PremiumPricingSample struct {
	MemberCount     int64 `json:"member_count" binding:"required,gt=0"`
	Days            int64 `json:"days" binding:"required,gt=0"`
	ExtraStorageMiB int64 `json:"extra_storage_mib"`
}

type PremiumPricingPreview struct {
	Sample          PremiumPricingSample `json:"sample"`
	BaseTokens      int64                `json:"base_tokens"`
	CapacityTokens  int64                `json:"capacity_tokens"`
	StorageTokens   int64                `json:"storage_tokens"`
	SubtotalTokens  int64                `json:"subtotal_tokens"`
	DiscountTokens  int64                `json:"discount_tokens"`
	DiscountPercent float64              `json:"discount_percent"`
	PriceTokens     int64                `json:"price_tokens"`
}

type AdminPricingResponse struct {
	TokenPriceToman   int64                       `json:"token_price_toman"`
	TokenPriceVersion int64                       `json:"token_price_version"`
	PriceUpdatedAt    time.Time                   `json:"price_updated_at"`
	CustomMinTokens   int64                       `json:"custom_min_tokens"`
	CustomMaxTokens   int64                       `json:"custom_max_tokens"`
	PackagesVersion   int64                       `json:"packages_version"`
	Packages          []AdminTokenPackageResponse `json:"packages"`
	Premium           PremiumTariffResponse       `json:"premium"`
	Allowances        PricingAllowancesResponse   `json:"allowances"`
	SettingsUpdatedAt time.Time                   `json:"settings_updated_at"`
}

type AdminPricingPreviewRequest struct {
	PriceToman *int64                    `json:"price_toman"`
	Packages   *[]TokenPackageInput      `json:"packages"`
	Premium    *SavePremiumTariffRequest `json:"premium"`
	Sample     *PremiumPricingSample     `json:"sample"`
}

type AdminPricingPreviewResponse struct {
	Before        AdminPricingResponse  `json:"before"`
	After         AdminPricingResponse  `json:"after"`
	PremiumBefore PremiumPricingPreview `json:"premium_before"`
	PremiumAfter  PremiumPricingPreview `json:"premium_after"`
}
