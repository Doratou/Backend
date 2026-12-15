package entity

import (
	"encoding/json"
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/finance"
)

const (
	FreeGroupMemberLimit      = 100
	GroupBaseStorageBytes     = 100 << 20
	GroupStoragePurchaseBytes = 1 << 30
	PremiumStorageStepMiB     = 100
	InitialHamyarUses         = 4
)

type GroupPremiumQuote struct {
	ID                  string `gorm:"primaryKey"`
	GroupID             int64
	OwnerID             int64
	PlanVersion         int64
	PricingVersion      int64
	ExpiresAt           time.Time
	PriceTokens         int64
	MemberLimit         int64
	ExtraDays           int64
	AddedStorageBytes   int64
	AddedHamyarUses     int64
	IsInitial           bool
	AddedMembers        int64
	TokenPriceToman     *int64
	SharedExpenseID     *int64
	WalletTransactionID *int64
	PurchaseResponse    json.RawMessage `gorm:"type:jsonb"`
}

func (GroupPremiumQuote) TableName() string { return "group_premium_quotes" }

type GroupUploadReservation struct {
	ObjectKey         string `gorm:"primaryKey"`
	GroupID           *int64
	UserID            int64
	Type              enum.AttachmentType
	SizeBytes         int64
	SettlementStorage bool
	ExpiresAt         time.Time
	ConsumedAt        *time.Time
}

func (GroupUploadReservation) TableName() string { return "group_upload_reservations" }

type GroupSettlementSnapshot struct {
	GroupID         int64              `gorm:"primaryKey"`
	Positions       []finance.Position `gorm:"serializer:json"`
	Edges           []finance.Transfer `gorm:"serializer:json"`
	BalanceRevision string
	IsOptimal       bool
}

func (GroupSettlementSnapshot) TableName() string { return "group_settlement_snapshots" }
