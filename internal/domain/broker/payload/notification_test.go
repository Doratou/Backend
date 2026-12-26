package payload

import "testing"

func TestTargetType_IsValid(t *testing.T) {
	valid := []TargetType{TargetUsers, TargetGroups, TargetBroadcast}
	for _, tt := range valid {
		if !tt.IsValid() {
			t.Errorf("expected TargetType %q to be valid", tt)
		}
	}

	invalid := []TargetType{"", "channel", "all", "USERS"}
	for _, tt := range invalid {
		if tt.IsValid() {
			t.Errorf("expected TargetType %q to be invalid", tt)
		}
	}
}

func TestNotificationEvent_IsValid(t *testing.T) {
	valid := []NotificationEvent{
		NotificationEventFriendRequestReceived,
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
		NotificationEventGroupPremiumExpiring,
		NotificationEventTokenPriceUpdated,
		NotificationEventGroupAnnouncement,
		NotificationEventHamyarTripSuggestionReady,
		NotificationEventUserAppReviewReminder,
		NotificationEventBadgeTierUpgraded,
	}
	for _, ev := range valid {
		if !ev.IsValid() {
			t.Errorf("expected NotificationEvent %q to be valid", ev)
		}
	}

	invalid := []NotificationEvent{"", "unknown.event", "ws.connected"}
	for _, ev := range invalid {
		if ev.IsValid() {
			t.Errorf("expected NotificationEvent %q to be invalid", ev)
		}
	}
}
