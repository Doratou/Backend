package event

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

// SettlementCreated is raised after a debtor records a pending settlement payment.
type SettlementCreated struct {
	BaseEvent
	SettlementID int64
	GroupID      int64
	GroupTitle   string
	FromUserID   int64
	FromUserName string
	ToUserID     int64
	ToUserName   string
	AmountToman  int64
}

func (SettlementCreated) EventType() EventType { return "settlement.created" }

// SettlementResponded is raised after a settlement recipient confirms or rejects a payment.
type SettlementResponded struct {
	BaseEvent
	SettlementID int64
	GroupID      int64
	FromUserID   int64
	ToUserID     int64
	Status       enum.SettlementStatus
	PaidAt       time.Time
	CreatedAt    time.Time
	ConfirmedAt  *time.Time
}

func (SettlementResponded) EventType() EventType { return "settlement.responded" }

// SettlementDebtReminderDue is raised after claiming a periodic debt reminder for a member.
type SettlementDebtReminderDue struct {
	BaseEvent
	GroupID      int64
	GroupTitle   string
	DebtorUserID int64
	AmountToman  int64
	DeadlineAt   *time.Time
}

func (SettlementDebtReminderDue) EventType() EventType { return "settlement.debt_reminder_due" }

// SettlementReviewReminderDue is raised after claiming a settling-stage review reminder for a creditor.
type SettlementReviewReminderDue struct {
	BaseEvent
	GroupID            int64
	GroupTitle         string
	CreditorUserID     int64
	PendingAmountToman int64
	DeadlineAt         *time.Time
}

func (SettlementReviewReminderDue) EventType() EventType { return "settlement.review_reminder_due" }
