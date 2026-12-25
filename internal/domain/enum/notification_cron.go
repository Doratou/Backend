package enum

// NotificationCronClaimType identifies a one-shot or periodic cron claim category stored in notification_cron_claims.
type NotificationCronClaimType string

const (
	NotificationCronClaimGroupPremiumExpiring NotificationCronClaimType = "GROUP_PREMIUM_EXPIRING"
	NotificationCronClaimUserAppReview30D     NotificationCronClaimType = "USER_APP_REVIEW_30D"
)

func (n NotificationCronClaimType) IsValid() bool {
	switch n {
	case NotificationCronClaimGroupPremiumExpiring, NotificationCronClaimUserAppReview30D:
		return true
	default:
		return false
	}
}

// DongReminderStatus tracks the lifecycle state of a peer-to-peer dong reminder pair.
type DongReminderStatus string

const (
	DongReminderStatusActive    DongReminderStatus = "ACTIVE"
	DongReminderStatusExhausted DongReminderStatus = "EXHAUSTED"
)

func (d DongReminderStatus) IsValid() bool {
	switch d {
	case DongReminderStatusActive, DongReminderStatusExhausted:
		return true
	default:
		return false
	}
}
