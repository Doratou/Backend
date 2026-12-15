package DB

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

type GroupPlanUsage struct {
	ActiveMembers              int64
	StorageUsedBytes           int64
	SettlementReceiptUsedBytes int64
	PremiumStartedAt           *time.Time
	PaidHamyarUses             int64
}

type GroupPremiumPayment struct {
	entity.GroupPremiumQuote
	PurchasedAt time.Time
	PayerName   string
}

type GroupPremiumPaymentTotals struct {
	PayerID             int64
	PayerMemberID       int64
	ExpenseID           *int64
	PaymentCount        int64
	TotalTokens         int64
	UnsharedTokens      int64
	UnsharedCount       int64
	UnpricedCount       int64
	TotalAmountToman    int64
	UnsharedAmountToman int64
}

type GroupUploadRepository interface {
	ReserveUploads(ctx context.Context, reservations []entity.GroupUploadReservation) error
	ValidateUpload(ctx context.Context, key string, groupID *int64, userID int64, kind enum.AttachmentType, size int64) error
	ConsumeUpload(ctx context.Context, key string, groupID *int64, userID int64, kind enum.AttachmentType, size int64) error
	ExpiredUploads(ctx context.Context, limit int) ([]string, error)
	DeleteExpiredUploads(ctx context.Context, keys []string) error
}

type GroupPlanRepository interface {
	FindGroup(ctx context.Context, groupID int64, lock bool) (*entity.Group, error)
	Usage(ctx context.Context, groupID int64) (GroupPlanUsage, error)
	UpdatePremium(ctx context.Context, group *entity.Group) error
	CreateQuote(ctx context.Context, quote *entity.GroupPremiumQuote) error
	FindQuote(ctx context.Context, quoteID string, groupID, ownerID int64) (*entity.GroupPremiumQuote, error)
	CompleteQuote(ctx context.Context, quoteID string, transactionID int64, response json.RawMessage) error
	ListPremiumPayments(ctx context.Context, groupID int64, limit, offset int) ([]GroupPremiumPayment, error)
	PremiumPaymentTotals(ctx context.Context, groupID int64) ([]GroupPremiumPaymentTotals, error)
	LinkPremiumPayments(ctx context.Context, groupID, payerID, expenseID int64) error
	DueGroups(ctx context.Context, limit int) ([]int64, error)
	SettlingGroupsWithoutPending(ctx context.Context, afterID int64, limit int) ([]int64, error)
	EnterSettlement(ctx context.Context, groupID int64, startedAt time.Time) error
	HasPendingSettlements(ctx context.Context, groupID int64) (bool, error)
	CancelPendingSettlements(ctx context.Context, groupID int64, now time.Time) error
	SaveSettlementSnapshot(ctx context.Context, snapshot *entity.GroupSettlementSnapshot) error
	FindSettlementSnapshot(ctx context.Context, groupID int64) (*entity.GroupSettlementSnapshot, error)
	DebtReminderGroups(ctx context.Context, afterID int64, limit int) ([]int64, error)
	ClaimDebtReminder(ctx context.Context, groupID, userID int64, key string) (bool, error)
	PendingSettlementTotals(ctx context.Context, groupID int64) ([]PendingSettlementTotal, error)
}

type PendingSettlementTotal struct {
	FromMemberID int64
	ToMemberID   int64
	AmountToman  int64
}
