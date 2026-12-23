package event

import "time"

// GroupPremiumExpiring is raised once per premium expiration window when a group enters the final 20% of its active duration.
type GroupPremiumExpiring struct {
	BaseEvent
	GroupID          int64
	GroupTitle       string
	OwnerUserID      int64
	RecipientUserIDs []int64
	PremiumStartedAt time.Time
	PremiumUntil     time.Time
	RemainingHours   int64
	RemainingDays    int64
	TotalDays        int64
}

func (GroupPremiumExpiring) EventType() EventType { return "group.premium_expiring" }

// UserAppReviewReminderDue is raised once per active user after 30+ days since registration.
type UserAppReviewReminderDue struct {
	BaseEvent
	UserID         int64
	UserName       string
	RegisteredDays int64
	RegisteredAt   time.Time
	ReviewURL      string
}

func (UserAppReviewReminderDue) EventType() EventType { return "user.app_review_reminder_due" }

// SettlementDongReminderDue is raised for an active group's unpaid peer-to-peer debt after the grace/backoff window elapses.
type SettlementDongReminderDue struct {
	BaseEvent
	GroupID       int64
	GroupTitle    string
	DebtorUserID  int64
	CreditorID    int64
	CreditorName  string
	AmountToman   int64
	ReminderCount int
	DeadlineAt    *time.Time
}

func (SettlementDongReminderDue) EventType() EventType { return "settlement.dong_reminder_due" }
