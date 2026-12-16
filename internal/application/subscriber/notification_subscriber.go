package subscriber

import (
	"context"
	"errors"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/event"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type notificationHandlers struct {
	notifSvc  adapter.NotificationService
	groupRepo domain_db.GroupRepository
	userRepo  domain_db.UserRepository
}

// RegisterNotificationSubscribers attaches NotificationService reactions to the central EventBus
// for the main HTTP application process.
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

	h := &notificationHandlers{
		notifSvc:  notifSvc,
		groupRepo: groupRepo,
		userRepo:  userRepo,
	}

	var subs []event.Subscription
	add := func(s event.Subscription, err error) error {
		if err != nil {
			for _, existing := range subs {
				existing.Unsubscribe()
			}
			return err
		}
		subs = append(subs, s)
		return nil
	}

	if err := add(event.Subscribe(sub, h.onSettlementDebtReminderDue)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onSettlementReviewReminderDue)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onHamyarTripSuggestionReady)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onAdminReportReviewed)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onTokenPriceUpdated)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onGroupMemberLeft)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onGroupInviteSent)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onGroupMemberJoined)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onPollCreated)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onPollClosed)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onLuckyDrawCreated)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onLuckyDrawCompleted)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onChecklistUpdated)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onFriendRequestSent)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onFriendRequestResponded)); err != nil {
		return nil, err
	}
	if err := add(event.Subscribe(sub, h.onSettlementCreated)); err != nil {
		return nil, err
	}

	return subs, nil
}

// RegisterHamyarNotificationSubscribers attaches only the Hamyar completion/failure handler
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

	h := &notificationHandlers{notifSvc: notifSvc}
	s, err := event.Subscribe(sub, h.onHamyarTripSuggestionReady)
	if err != nil {
		return nil, err
	}
	return []event.Subscription{s}, nil
}

func (h *notificationHandlers) resolveGroupTitle(ctx context.Context, groupID int64) string {
	if h.groupRepo == nil || groupID <= 0 {
		return ""
	}
	group, _, err := h.groupRepo.FindByID(ctx, groupID)
	if err != nil || group == nil {
		return ""
	}
	return group.Title
}

func (h *notificationHandlers) resolveUserProfile(ctx context.Context, userID int64) (string, int64) {
	if h.userRepo == nil || userID <= 0 {
		return "", 0
	}
	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return "", 0
	}
	var avatarID int64
	if user.AvatarAttachmentID != nil {
		avatarID = *user.AvatarAttachmentID
	}
	return user.Name, avatarID
}

func (h *notificationHandlers) onSettlementDebtReminderDue(ctx context.Context, ev event.SettlementDebtReminderDue) error {
	groupID := ev.GroupID
	return h.notifSvc.DispatchToUser(ctx, ev.DebtorUserID, nil, &groupID, payload.NotificationEventSettlementDebtReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.AmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
}

func (h *notificationHandlers) onSettlementReviewReminderDue(ctx context.Context, ev event.SettlementReviewReminderDue) error {
	groupID := ev.GroupID
	return h.notifSvc.DispatchToUser(ctx, ev.CreditorUserID, nil, &groupID, payload.NotificationEventSettlementReviewReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.PendingAmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
}

func (h *notificationHandlers) onHamyarTripSuggestionReady(ctx context.Context, ev event.HamyarTripSuggestionReady) error {
	groupID := ev.GroupID
	return h.notifSvc.DispatchToUser(ctx, ev.UserID, nil, &groupID, payload.NotificationEventHamyarTripSuggestionReady, payload.HamyarTripSuggestionReadyData{
		SuggestionID: ev.SuggestionID,
		GroupID:      ev.GroupID,
		CityName:     ev.CityName,
		Status:       string(ev.Status),
		ErrorMessage: ev.ErrorMessage,
		CompletedAt:  ev.OccurredAt(),
	})
}
