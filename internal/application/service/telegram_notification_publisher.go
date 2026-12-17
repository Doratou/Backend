package service

import (
	"context"
	"errors"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type telegramNotificationPublisher struct {
	brokerPub domain_broker.Publisher
	userRepo  domain_repo.UserRepository
	prefRepo  domain_repo.NotificationPreferenceRepository
}

// NewTelegramNotificationPublisher creates a publisher service that resolves eligible Telegram recipients
// and preferences up front before enqueuing messages onto RabbitMQ (ex.notifications.direct / rk.telegram).
func NewTelegramNotificationPublisher(
	brokerPub domain_broker.Publisher,
	userRepo domain_repo.UserRepository,
	prefRepo domain_repo.NotificationPreferenceRepository,
) adapter.TelegramNotificationPublisher {
	return &telegramNotificationPublisher{
		brokerPub: brokerPub,
		userRepo:  userRepo,
		prefRepo:  prefRepo,
	}
}

func (s *telegramNotificationPublisher) DispatchToUser(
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
	return s.DispatchToUsers(ctx, []int64{recipientID}, actorID, event, data, opts...)
}

func (s *telegramNotificationPublisher) DispatchToUsers(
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

	if err := s.requireDependencies(); err != nil {
		return err
	}

	rawTargets, err := s.userRepo.FindTelegramTargetsByIDs(ctx, uniqueIDs)
	if err != nil {
		return err
	}
	return s.filterAndPublishTargets(ctx, rawTargets, actorID, event, data, opts...)
}

func (s *telegramNotificationPublisher) DispatchToGroup(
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
	if err := s.requireDependencies(); err != nil {
		return err
	}

	var rawTargets []domain_repo.UserTelegramTarget
	if len(recipientUserIDs) > 0 {
		uniqueIDs, ok := uniquePositiveTargetIDs(recipientUserIDs)
		if !ok {
			return exception.ErrBadRequest
		}
		var err error
		rawTargets, err = s.userRepo.FindTelegramTargetsByIDs(ctx, uniqueIDs)
		if err != nil {
			return err
		}
	} else {
		var err error
		rawTargets, err = s.userRepo.FindTelegramTargetsByGroupIDs(ctx, []int64{groupID})
		if err != nil {
			return err
		}
	}

	return s.filterAndPublishTargets(ctx, rawTargets, actorID, event, data, opts...)
}

func (s *telegramNotificationPublisher) Broadcast(
	ctx context.Context,
	actorID *int64,
	event payload.NotificationEvent,
	data any,
	opts ...domain_broker.PublishOption,
) error {
	return s.publish(ctx, payload.TargetBroadcast, nil, nil, actorID, event, data, opts...)
}

func (s *telegramNotificationPublisher) requireDependencies() error {
	if s.brokerPub == nil {
		return exception.Wrap(exception.ErrInternal, errors.New("telegram notification broker publisher is not configured"))
	}
	if s.userRepo == nil {
		return exception.Wrap(exception.ErrInternal, errors.New("telegram notification user repository is not configured"))
	}
	if s.prefRepo == nil {
		return exception.Wrap(exception.ErrInternal, errors.New("telegram notification preference repository is not configured"))
	}
	return nil
}

func (s *telegramNotificationPublisher) filterAndPublishTargets(
	ctx context.Context,
	rawTargets []domain_repo.UserTelegramTarget,
	actorID *int64,
	event payload.NotificationEvent,
	data any,
	opts ...domain_broker.PublishOption,
) error {
	linked := make([]payload.TelegramRecipientTarget, 0, len(rawTargets))
	candidateIDs := make([]int64, 0, len(rawTargets))
	seen := make(map[int64]struct{}, len(rawTargets))

	for _, t := range rawTargets {
		if t.UserID <= 0 || t.TelegramChatID == nil || *t.TelegramChatID == 0 {
			continue
		}
		if _, exists := seen[t.UserID]; exists {
			continue
		}
		seen[t.UserID] = struct{}{}
		linked = append(linked, payload.TelegramRecipientTarget{
			UserID: t.UserID,
			ChatID: *t.TelegramChatID,
		})
		candidateIDs = append(candidateIDs, t.UserID)
	}

	if len(linked) == 0 {
		return nil
	}

	if payload.IsEventToggleableOnPlatform(enum.NotificationPlatformTelegram, event) {
		disabled, err := s.prefRepo.FindDisabledUserIDs(ctx, candidateIDs, enum.NotificationPlatformTelegram, event)
		if err != nil {
			return err
		}
		if len(disabled) > 0 {
			filtered := make([]payload.TelegramRecipientTarget, 0, len(linked))
			filteredIDs := make([]int64, 0, len(linked))
			for _, t := range linked {
				if disabled[t.UserID] {
					continue
				}
				filtered = append(filtered, t)
				filteredIDs = append(filteredIDs, t.UserID)
			}
			linked = filtered
			candidateIDs = filteredIDs
		}
	}

	if len(linked) == 0 {
		return nil
	}

	return s.publish(ctx, payload.TargetUsers, candidateIDs, linked, actorID, event, data, opts...)
}

func (s *telegramNotificationPublisher) publish(
	ctx context.Context,
	targetType payload.TargetType,
	targetIDs []int64,
	targets []payload.TelegramRecipientTarget,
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
		Targets:    targets,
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
