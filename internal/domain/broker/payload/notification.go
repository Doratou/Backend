package payload

// TargetType defines the delivery scope for notification events across transport channels.
type TargetType string

const (
	// TargetUsers targets a single or multiple users by IDs.
	TargetUsers TargetType = "users"

	// TargetGroups targets all active members of one or multiple groups.
	TargetGroups TargetType = "groups"

	// TargetBroadcast targets all active eligible recipients.
	TargetBroadcast TargetType = "broadcast"
)

func (t TargetType) IsValid() bool {
	switch t {
	case TargetUsers, TargetGroups, TargetBroadcast:
		return true
	default:
		return false
	}
}

// NotificationEvent defines strongly-typed identifiers for all domain notification events
// shared across delivery channels (e.g. WebSocket, Telegram, and persisted notification logs).
type NotificationEvent string

const (
	// 1. Friend Request Events
	NotificationEventFriendRequestReceived  NotificationEvent = "friend_request.received"
	NotificationEventFriendRequestResponded NotificationEvent = "friend_request.responded"

	// 2. Settlement Events
	NotificationEventSettlementPaid           NotificationEvent = "settlement.paid"
	NotificationEventSettlementDebtReminder   NotificationEvent = "settlement.debt_reminder"
	NotificationEventSettlementReviewReminder NotificationEvent = "settlement.review_reminder"
	NotificationEventSettlementDongReminder   NotificationEvent = "settlement.dong_reminder"

	// 3. Poll Events
	NotificationEventPollCreated NotificationEvent = "poll.created"
	NotificationEventPollClosed  NotificationEvent = "poll.closed"

	// 4. Draw / Lottery Events
	NotificationEventDrawCreated NotificationEvent = "draw.created"
	NotificationEventDrawResult  NotificationEvent = "draw.result"

	// 5. Checklist Events
	NotificationEventChecklistUpdated NotificationEvent = "checklist.updated"

	// 6. Admin Report Events
	NotificationEventAdminReportAnswered NotificationEvent = "admin_report.answered"

	// 7. Group Membership & Invite Events
	NotificationEventGroupMemberJoined   NotificationEvent = "group.member_joined"
	NotificationEventGroupMemberLeft     NotificationEvent = "group.member_left"
	NotificationEventGroupInviteReceived NotificationEvent = "group.invite_received"

	// 8. Token Price Events
	NotificationEventTokenPriceUpdated NotificationEvent = "token.price_updated"

	// 9. Manual / Custom Announcement Events (Owner to Group)
	NotificationEventGroupAnnouncement NotificationEvent = "group.announcement"

	// 10. Hamyar AI Events
	NotificationEventHamyarTripSuggestionReady NotificationEvent = "hamyar.trip_suggestion_ready"

	// 11. Group Plan & Lifecycle Events
	NotificationEventGroupPremiumExpiring NotificationEvent = "group.premium_expiring"

	// 12. User Retention & App Feedback Events
	NotificationEventUserAppReviewReminder NotificationEvent = "user.app_review_reminder"

	// 13. Badge & Achievement Events
	NotificationEventBadgeTierUpgraded NotificationEvent = "badge.tier_upgraded"
)

func (e NotificationEvent) IsValid() bool {
	switch e {
	case NotificationEventFriendRequestReceived,
		NotificationEventFriendRequestResponded,
		NotificationEventSettlementPaid,
		NotificationEventSettlementDebtReminder,
		NotificationEventSettlementReviewReminder,
		NotificationEventSettlementDongReminder,
		NotificationEventPollCreated,
		NotificationEventPollClosed,
		NotificationEventDrawCreated,
		NotificationEventDrawResult,
		NotificationEventChecklistUpdated,
		NotificationEventAdminReportAnswered,
		NotificationEventGroupMemberJoined,
		NotificationEventGroupMemberLeft,
		NotificationEventGroupInviteReceived,
		NotificationEventTokenPriceUpdated,
		NotificationEventGroupAnnouncement,
		NotificationEventHamyarTripSuggestionReady,
		NotificationEventGroupPremiumExpiring,
		NotificationEventUserAppReviewReminder,
		NotificationEventBadgeTierUpgraded:
		return true
	default:
		return false
	}
}
