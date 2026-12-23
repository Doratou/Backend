package subscriber

import (
	"errors"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/subscriber/handler"
	"github.com/Doratou/Backend/internal/domain/event"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

// RegisterTelegramSubscribers attaches Telegram notification handlers to the central EventBus.
// Enabled events:
//   - friend_request.received (FriendRequestSent)
//   - friend_request.responded (FriendRequestResponded)
//   - group.invite_received (GroupInviteSent)
//   - group.announcement (GroupAnnouncementCreated)
//   - group.premium_expiring (GroupPremiumExpiring)
//   - settlement.paid (SettlementCreated)
//   - settlement.debt_reminder (SettlementDebtReminderDue)
//   - settlement.review_reminder (SettlementReviewReminderDue)
//   - settlement.dong_reminder (SettlementDongReminderDue)
//   - poll.created (PollCreated)
//   - admin_report.answered (AdminReportReviewed)
//   - user.app_review_reminder (UserAppReviewReminderDue)
func RegisterTelegramSubscribers(
	sub event.Subscriber,
	tgSvc adapter.TelegramNotificationPublisher,
	groupRepo domain_db.GroupRepository,
	userRepo domain_db.UserRepository,
) ([]event.Subscription, error) {
	if sub == nil {
		return nil, errors.New("telegram subscriber: event subscriber is nil")
	}
	if tgSvc == nil {
		return nil, errors.New("telegram subscriber: telegram notification service is nil")
	}

	h := handler.NewTelegramNotificationHandler(tgSvc, groupRepo, userRepo)

	var batch subscriptionBatch
	steps := []error{
		batch.add(event.Subscribe(sub, h.OnFriendRequestSent)),
		batch.add(event.Subscribe(sub, h.OnFriendRequestResponded)),
		batch.add(event.Subscribe(sub, h.OnGroupInviteSent)),
		batch.add(event.Subscribe(sub, h.OnGroupAnnouncementCreated)),
		batch.add(event.Subscribe(sub, h.OnGroupPremiumExpiring)),
		batch.add(event.Subscribe(sub, h.OnSettlementCreated)),
		batch.add(event.Subscribe(sub, h.OnSettlementDebtReminderDue)),
		batch.add(event.Subscribe(sub, h.OnSettlementReviewReminderDue)),
		batch.add(event.Subscribe(sub, h.OnSettlementDongReminderDue)),
		batch.add(event.Subscribe(sub, h.OnPollCreated)),
		batch.add(event.Subscribe(sub, h.OnAdminReportReviewed)),
		batch.add(event.Subscribe(sub, h.OnUserAppReviewReminderDue)),
	}
	for _, err := range steps {
		if err != nil {
			return nil, err
		}
	}

	return batch.subs, nil
}
