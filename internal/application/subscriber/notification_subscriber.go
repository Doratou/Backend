package subscriber

import (
	"errors"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/subscriber/handler"
	"github.com/Doratou/Backend/internal/domain/event"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

// RegisterNotificationSubscribers attaches all in-app/WebSocket notification handlers
// to the central EventBus for the main HTTP application process.
func RegisterNotificationSubscribers(
	sub event.Subscriber,
	notifSvc adapter.NotificationService,
	groupRepo domain_db.GroupRepository,
	userRepo domain_db.UserRepository,
) ([]event.Subscription, error) {
	if sub == nil {
		return nil, errors.New("notification subscriber: event subscriber is nil")
	}
	if notifSvc == nil {
		return nil, errors.New("notification subscriber: notification service is nil")
	}

	h := handler.NewNotificationHandler(notifSvc, groupRepo, userRepo)

	var batch subscriptionBatch
	steps := []error{
		batch.add(event.Subscribe(sub, h.OnFriendRequestSent)),
		batch.add(event.Subscribe(sub, h.OnFriendRequestResponded)),
		batch.add(event.Subscribe(sub, h.OnGroupInviteSent)),
		batch.add(event.Subscribe(sub, h.OnGroupMemberJoined)),
		batch.add(event.Subscribe(sub, h.OnGroupMemberLeft)),
		batch.add(event.Subscribe(sub, h.OnGroupAnnouncementCreated)),
		batch.add(event.Subscribe(sub, h.OnGroupPremiumExpiring)),
		batch.add(event.Subscribe(sub, h.OnSettlementCreated)),
		batch.add(event.Subscribe(sub, h.OnSettlementDebtReminderDue)),
		batch.add(event.Subscribe(sub, h.OnSettlementReviewReminderDue)),
		batch.add(event.Subscribe(sub, h.OnSettlementDongReminderDue)),
		batch.add(event.Subscribe(sub, h.OnPollCreated)),
		batch.add(event.Subscribe(sub, h.OnPollClosed)),
		batch.add(event.Subscribe(sub, h.OnLuckyDrawCreated)),
		batch.add(event.Subscribe(sub, h.OnLuckyDrawCompleted)),
		batch.add(event.Subscribe(sub, h.OnChecklistUpdated)),
		batch.add(event.Subscribe(sub, h.OnHamyarTripSuggestionReady)),
		batch.add(event.Subscribe(sub, h.OnAdminReportReviewed)),
		batch.add(event.Subscribe(sub, h.OnTokenPriceUpdated)),
		batch.add(event.Subscribe(sub, h.OnUserAppReviewReminderDue)),
		batch.add(event.Subscribe(sub, h.OnBadgeTierUpgraded)),
	}
	for _, err := range steps {
		if err != nil {
			return nil, err
		}
	}

	return batch.subs, nil
}

// RegisterHamyarNotificationSubscribers attaches only the Hamyar AI completion handler
// needed inside the standalone Hamyar RabbitMQ worker process.
func RegisterHamyarNotificationSubscribers(
	sub event.Subscriber,
	notifSvc adapter.NotificationService,
) ([]event.Subscription, error) {
	if sub == nil {
		return nil, errors.New("notification subscriber: event subscriber is nil")
	}
	if notifSvc == nil {
		return nil, errors.New("notification subscriber: notification service is nil")
	}

	h := handler.NewNotificationHandler(notifSvc, nil, nil)
	s, err := event.Subscribe(sub, h.OnHamyarTripSuggestionReady)
	if err != nil {
		return nil, err
	}
	return []event.Subscription{s}, nil
}

// RegisterTelegramBotActionSubscribers attaches only the DB/WS and Telegram notification
// handlers triggered by one-click Telegram bot actions (FriendRequestResponded and GroupMemberJoined).
func RegisterTelegramBotActionSubscribers(
	sub event.Subscriber,
	notifSvc adapter.NotificationService,
	tgSvc adapter.TelegramNotificationPublisher,
	groupRepo domain_db.GroupRepository,
	userRepo domain_db.UserRepository,
) ([]event.Subscription, error) {
	if sub == nil {
		return nil, errors.New("notification subscriber: event subscriber is nil")
	}

	var batch subscriptionBatch
	if notifSvc != nil {
		h := handler.NewNotificationHandler(notifSvc, groupRepo, userRepo)
		if err := batch.add(event.Subscribe(sub, h.OnFriendRequestResponded)); err != nil {
			return nil, err
		}
		if err := batch.add(event.Subscribe(sub, h.OnGroupMemberJoined)); err != nil {
			return nil, err
		}
		if err := batch.add(event.Subscribe(sub, h.OnBadgeTierUpgraded)); err != nil {
			return nil, err
		}
	}
	if tgSvc != nil {
		tgH := handler.NewTelegramNotificationHandler(tgSvc, groupRepo, userRepo)
		if err := batch.add(event.Subscribe(sub, tgH.OnFriendRequestResponded)); err != nil {
			return nil, err
		}
	}

	return batch.subs, nil
}
