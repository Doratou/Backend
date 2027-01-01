package event_test

import (
	"testing"

	"github.com/Doratou/Backend/internal/domain/event"
)

func TestDomainEventsHaveUniqueNonEmptyTypes(t *testing.T) {
	all := []event.Event{
		event.FriendRequestSent{},
		event.FriendRequestResponded{},
		event.SettlementCreated{},
		event.SettlementResponded{},
		event.SettlementDebtReminderDue{},
		event.SettlementReviewReminderDue{},
		event.PollCreated{},
		event.PollClosed{},
		event.PollVoted{},
		event.ExpenseCreated{},
		event.GalleryMediaAdded{},
		event.LuckyDrawCreated{},
		event.LuckyDrawCompleted{},
		event.ChecklistUpdated{},
		event.AdminReportReviewed{},
		event.GroupMemberLeft{},
		event.GroupAnnouncementCreated{},
		event.GroupClosed{},
		event.BadgeTierUpgraded{},
		event.GroupInviteSent{},
		event.GroupMemberJoined{},
		event.TokenPriceUpdated{},
		event.HamyarTripSuggestionReady{},
		event.GroupPremiumExpiring{},
		event.UserAppReviewReminderDue{},
		event.SettlementDongReminderDue{},
	}

	seen := make(map[event.EventType]struct{}, len(all))
	for _, ev := range all {
		et := ev.EventType()
		if et == "" {
			t.Fatalf("event %T returned empty EventType", ev)
		}
		if _, exists := seen[et]; exists {
			t.Fatalf("duplicate EventType %q on %T", et, ev)
		}
		seen[et] = struct{}{}
	}
}
