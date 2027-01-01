package payload

import (
	"testing"

	"github.com/Doratou/Backend/internal/domain/enum"
)

func TestNotificationEventPolicyMatrix(t *testing.T) {
	wsSpecs := SupportedEventsForPlatform(enum.NotificationPlatformWebSocket)
	if len(wsSpecs) != 21 {
		t.Fatalf("expected 21 websocket events, got %d", len(wsSpecs))
	}

	tgSpecs := SupportedEventsForPlatform(enum.NotificationPlatformTelegram)
	if len(tgSpecs) != 11 {
		t.Fatalf("expected 11 telegram events, got %d", len(tgSpecs))
	}

	var wsToggleable, wsMandatory int
	for _, s := range wsSpecs {
		if s.Toggleable {
			wsToggleable++
		} else {
			wsMandatory++
		}
	}
	if wsToggleable != 15 || wsMandatory != 6 {
		t.Fatalf("unexpected websocket policy counts: toggleable=%d mandatory=%d", wsToggleable, wsMandatory)
	}

	var tgToggleable, tgMandatory int
	for _, s := range tgSpecs {
		if s.Toggleable {
			tgToggleable++
		} else {
			tgMandatory++
		}
	}
	if tgToggleable != 6 || tgMandatory != 5 {
		t.Fatalf("unexpected telegram policy counts: toggleable=%d mandatory=%d", tgToggleable, tgMandatory)
	}

	// Spot-check group.invite_received (toggleable on both) and group.announcement (mandatory on both).
	if !IsEventToggleableOnPlatform(enum.NotificationPlatformTelegram, NotificationEventGroupInviteReceived) {
		t.Fatal("expected group.invite_received to be toggleable on telegram")
	}
	if !IsEventToggleableOnPlatform(enum.NotificationPlatformWebSocket, NotificationEventGroupInviteReceived) {
		t.Fatal("expected group.invite_received to be toggleable on websocket")
	}
	if IsEventToggleableOnPlatform(enum.NotificationPlatformTelegram, NotificationEventGroupAnnouncement) {
		t.Fatal("expected group.announcement to be mandatory (non-toggleable) on telegram")
	}
	if IsEventToggleableOnPlatform(enum.NotificationPlatformWebSocket, NotificationEventGroupAnnouncement) {
		t.Fatal("expected group.announcement to be mandatory (non-toggleable) on websocket")
	}
	if IsEventSupportedOnPlatform(enum.NotificationPlatformTelegram, NotificationEventPollClosed) {
		t.Fatal("expected poll.closed to be unsupported on telegram")
	}
	if IsEventSupportedOnPlatform(enum.NotificationPlatform("sms"), NotificationEventPollCreated) {
		t.Fatal("expected unknown platform to be unsupported")
	}

	if !IsEventToggleableOnPlatform(enum.NotificationPlatformWebSocket, NotificationEventGroupPremiumExpiring) {
		t.Fatal("expected group.premium_expiring to be toggleable on websocket")
	}
	if IsEventSupportedOnPlatform(enum.NotificationPlatformTelegram, NotificationEventGroupPremiumExpiring) {
		t.Fatal("expected group.premium_expiring to be unsupported on telegram")
	}
	if !IsEventToggleableOnPlatform(enum.NotificationPlatformWebSocket, NotificationEventSettlementDongReminder) ||
		!IsEventToggleableOnPlatform(enum.NotificationPlatformTelegram, NotificationEventSettlementDongReminder) {
		t.Fatal("expected settlement.dong_reminder to be toggleable on websocket and telegram")
	}
	if !IsEventSupportedOnPlatform(enum.NotificationPlatformWebSocket, NotificationEventUserAppReviewReminder) ||
		IsEventToggleableOnPlatform(enum.NotificationPlatformWebSocket, NotificationEventUserAppReviewReminder) {
		t.Fatal("expected user.app_review_reminder to be mandatory on websocket")
	}
	if !IsEventSupportedOnPlatform(enum.NotificationPlatformTelegram, NotificationEventUserAppReviewReminder) ||
		IsEventToggleableOnPlatform(enum.NotificationPlatformTelegram, NotificationEventUserAppReviewReminder) {
		t.Fatal("expected user.app_review_reminder to be mandatory on telegram")
	}
	if !IsEventToggleableOnPlatform(enum.NotificationPlatformWebSocket, NotificationEventBadgeTierUpgraded) {
		t.Fatal("expected badge.tier_upgraded to be toggleable on websocket")
	}
	if IsEventSupportedOnPlatform(enum.NotificationPlatformTelegram, NotificationEventBadgeTierUpgraded) {
		t.Fatal("expected badge.tier_upgraded to be unsupported on telegram")
	}
}
