package subscriber

import (
	"errors"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/subscriber/handler"
	"github.com/Doratou/Backend/internal/domain/event"
)

// RegisterBadgeSubscribers attaches all automatic badge progress and closing-award handlers
// to the central EventBus in the main HTTP application process.
func RegisterBadgeSubscribers(
	sub event.Subscriber,
	badgeSvc adapter.BadgeService,
) ([]event.Subscription, error) {
	if sub == nil {
		return nil, errors.New("badge subscriber: event subscriber is nil")
	}
	if badgeSvc == nil {
		return nil, errors.New("badge subscriber: badge service is nil")
	}

	h := handler.NewBadgeHandler(badgeSvc)
	var batch subscriptionBatch
	steps := []error{
		batch.add(event.Subscribe(sub, h.OnGroupClosed)),
		batch.add(event.Subscribe(sub, h.OnSettlementResponded)),
		batch.add(event.Subscribe(sub, h.OnExpenseCreated)),
		batch.add(event.Subscribe(sub, h.OnChecklistUpdated)),
		batch.add(event.Subscribe(sub, h.OnGalleryMediaAdded)),
		batch.add(event.Subscribe(sub, h.OnPollCreated)),
		batch.add(event.Subscribe(sub, h.OnPollVoted)),
		batch.add(event.Subscribe(sub, h.OnFriendRequestResponded)),
		batch.add(event.Subscribe(sub, h.OnLuckyDrawCompleted)),
	}
	for _, err := range steps {
		if err != nil {
			return nil, err
		}
	}
	return batch.subs, nil
}

// RegisterTelegramBadgeSubscribers attaches the badge handlers triggered inside the standalone
// Telegram bot process (friendship acceptance via inline actions).
func RegisterTelegramBadgeSubscribers(
	sub event.Subscriber,
	badgeSvc adapter.BadgeService,
) ([]event.Subscription, error) {
	if sub == nil {
		return nil, errors.New("badge subscriber: event subscriber is nil")
	}
	if badgeSvc == nil {
		return nil, errors.New("badge subscriber: badge service is nil")
	}

	h := handler.NewBadgeHandler(badgeSvc)
	s, err := event.Subscribe(sub, h.OnFriendRequestResponded)
	if err != nil {
		return nil, err
	}
	return []event.Subscription{s}, nil
}
