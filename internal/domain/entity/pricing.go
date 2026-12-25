package entity

import "time"

const (
	WalletMinTokens = 1
	WalletMaxTokens = 1000
)

type PremiumTariff struct {
	BaseTokens           int64
	SeatDayTokens        int64
	StorageStepTokens    int64
	HamyarTokens         int64
	DiscountStartTokens  int64
	DiscountFullAtTokens int64
	MaxDiscountPercent   int64
}

type PricingAllowances struct {
	ProfileRewardTokens int64
	FreeStorageMiB      int64 `gorm:"column:free_storage_mib"`
	InitialHamyarUses   int64
}

type PricingSettings struct {
	ID                int64
	PremiumTariff     `gorm:"embedded"`
	PricingAllowances `gorm:"embedded"`
	PricingVersion    int64
	PackagesVersion   int64
	UpdatedAt         time.Time
}

func (PricingSettings) TableName() string { return "pricing_settings" }

type TokenPackage struct {
	ID              string `gorm:"primaryKey"`
	TokenAmount     int64
	DiscountPercent int64
	IsPopular       bool
	IsActive        bool
}

func (TokenPackage) TableName() string { return "token_packages" }
