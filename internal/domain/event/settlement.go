package event

import "time"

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
