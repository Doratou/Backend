package entity

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

// NotificationCronClaim records an idempotent claim for a scheduled notification dispatch.
// Designed without foreign keys so group-level (user_id=0) and user-level (scope_id=0) claims share one table.
type NotificationCronClaim struct {
	ClaimType enum.NotificationCronClaimType `gorm:"column:claim_type;type:notification_cron_claim_type;primaryKey;not null" json:"claim_type"`
	ScopeID   int64                          `gorm:"column:scope_id;primaryKey;not null;default:0" json:"scope_id"`
	UserID    int64                          `gorm:"column:user_id;primaryKey;not null;default:0" json:"user_id"`
	ClaimKey  string                         `gorm:"column:claim_key;size:128;primaryKey;not null" json:"claim_key"`
	ClaimedAt time.Time                      `gorm:"column:claimed_at;not null;default:CURRENT_TIMESTAMP" json:"claimed_at"`
}

func (NotificationCronClaim) TableName() string {
	return "notification_cron_claims"
}

// SettlementDongReminderState tracks per-(group, debtor, creditor) reminder backoff state.
type SettlementDongReminderState struct {
	GroupID         int64                   `gorm:"column:group_id;primaryKey;not null" json:"group_id"`
	DebtorUserID    int64                   `gorm:"column:debtor_user_id;primaryKey;not null" json:"debtor_user_id"`
	CreditorUserID  int64                   `gorm:"column:creditor_user_id;primaryKey;not null" json:"creditor_user_id"`
	Status          enum.DongReminderStatus `gorm:"column:status;type:dong_reminder_status;not null;default:'ACTIVE'" json:"status"`
	LastAmountToman int64                   `gorm:"column:last_amount_toman;not null" json:"last_amount_toman"`
	ReminderCount   int                     `gorm:"column:reminder_count;not null;default:0" json:"reminder_count"`
	FirstObservedAt time.Time               `gorm:"column:first_observed_at;not null" json:"first_observed_at"`
	LastSentAt      *time.Time              `gorm:"column:last_sent_at" json:"last_sent_at,omitempty"`
	NextDueAt       *time.Time              `gorm:"column:next_due_at" json:"next_due_at,omitempty"`
}

func (SettlementDongReminderState) TableName() string {
	return "settlement_dong_reminder_states"
}
