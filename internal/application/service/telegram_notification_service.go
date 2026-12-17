package service

import (
	"context"
	"errors"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/exception"
)

type telegramNotificationService struct {
	brokerPub domain_broker.Publisher
}

// NewTelegramNotificationService creates a publisher service for sending Telegram notification events
// onto RabbitMQ (ex.notifications.direct / rk.telegram).
func NewTelegramNotificationService(brokerPub domain_broker.Publisher) adapter.TelegramNotificationService {
	return &telegramNotificationService{
		brokerPub: brokerPub,
	}
}

func (s *telegramNotificationService) DispatchToUser(
	ctx context.Context,
	recipientID int64,
	actorID *int64,
	event payload.NotificationEvent,
	data any,
	opts ...domain_broker.PublishOption,
) error {
	if recipientID <= 0 {
		return exception.ErrBadRequest
	}
	return s.publish(ctx, payload.TargetUsers, []int64{recipientID}, actorID, event, data, opts...)
}

func (s *telegramNotificationService) DispatchToUsers(
	ctx context.Context,
	recipientIDs []int64,
	actorID *int64,
	event payload.NotificationEvent,
	data any,
	opts ...domain_broker.PublishOption,
) error {
	if len(recipientIDs) == 0 {
		return nil
	}

	uniqueIDs, ok := uniquePositiveTargetIDs(recipientIDs)
	if !ok {
		return exception.ErrBadRequest
	}

	return s.publish(ctx, payload.TargetUsers, uniqueIDs, actorID, event, data, opts...)
}

func (s *telegramNotificationService) DispatchToGroup(
	ctx context.Context,
	groupID int64,
	actorID *int64,
	recipientUserIDs []int64,
	event payload.NotificationEvent,
	data any,
	opts ...domain_broker.PublishOption,
) error {
	if groupID <= 0 {
		return exception.ErrBadRequest
	}

	if len(recipientUserIDs) > 0 {
		uniqueIDs, ok := uniquePositiveTargetIDs(recipientUserIDs)
		if !ok {
			return exception.ErrBadRequest
		}
		return s.publish(ctx, payload.TargetUsers, uniqueIDs, actorID, event, data, opts...)
	}

	return s.publish(ctx, payload.TargetGroups, []int64{groupID}, actorID, event, data, opts...)
}

func (s *telegramNotificationService) Broadcast(
	ctx context.Context,
	actorID *int64,
	event payload.NotificationEvent,
	data any,
	opts ...domain_broker.PublishOption,
) error {
	return s.publish(ctx, payload.TargetBroadcast, nil, actorID, event, data, opts...)
}

func (s *telegramNotificationService) publish(
	ctx context.Context,
	targetType payload.TargetType,
	targetIDs []int64,
	actorID *int64,
	event payload.NotificationEvent,
	data any,
	opts ...domain_broker.PublishOption,
) error {
	if s.brokerPub == nil {
		return exception.Wrap(exception.ErrInternal, errors.New("telegram notification broker publisher is not configured"))
	}

	rawData, err := marshalRelayData(data)
	if err != nil {
		return exception.Wrap(exception.ErrBadRequest, err)
	}

	var senderID int64
	if actorID != nil && *actorID > 0 {
		senderID = *actorID
	}

	msgPayload := payload.TelegramNotificationPayload{
		Event:      event,
		TargetType: targetType,
		TargetIDs:  targetIDs,
		Data:       rawData,
		SenderID:   senderID,
		Timestamp:  time.Now().UTC(),
	}
	if err := msgPayload.Validate(); err != nil {
		return exception.Wrap(exception.ErrBadRequest, err)
	}

	pubOpts := make([]domain_broker.PublishOption, 0, len(opts)+1)
	pubOpts = append(pubOpts, domain_broker.WithUrgency(domain_broker.UrgencyStandard))
	pubOpts = append(pubOpts, opts...)

	if err := s.brokerPub.PublishJSON(
		ctx,
		domain_broker.NotificationExchange,
		domain_broker.TelegramRoutingKey,
		msgPayload,
		pubOpts...,
	); err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}

	return nil
}

func uniquePositiveTargetIDs(ids []int64) ([]int64, bool) {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, false
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}
