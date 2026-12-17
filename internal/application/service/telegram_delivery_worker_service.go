package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_cache "github.com/Doratou/Backend/internal/domain/repository/cache"
	tgInfra "github.com/Doratou/Backend/internal/infrastructure/telegram"
	"github.com/Doratou/Backend/pkg/tellogger"
	"github.com/go-telegram/bot"
)

const (
	telegramBroadcastBatchSize     = 500
	defaultTelegramIdempotencyTTL  = 24 * time.Hour
	defaultTelegramClaimTTL        = 2 * time.Minute
	defaultTelegramReleaseTimeout  = 3 * time.Second
	defaultTelegramSendCallTimeout = 10 * time.Second
)

type telegramDeliveryWorkerService struct {
	bot            *bot.Bot
	userRepo       domain_repo.UserRepository
	deliveryRepo   domain_cache.TelegramDeliveryRepository
	formatter      adapter.TelegramNotificationFormatter
	idempotencyTTL time.Duration
	logger         *tellogger.Logger
}

// NewTelegramDeliveryWorkerService creates a dispatch service that resolves notification targets,
// formats structured events, enforces per-recipient delivery idempotency, and sends via the shared bot client.
func NewTelegramDeliveryWorkerService(
	tgBot *bot.Bot,
	userRepo domain_repo.UserRepository,
	deliveryRepo domain_cache.TelegramDeliveryRepository,
	formatter adapter.TelegramNotificationFormatter,
	idempotencyTTL time.Duration,
	logger *tellogger.Logger,
) adapter.TelegramDeliveryWorkerService {
	if idempotencyTTL <= 0 {
		idempotencyTTL = defaultTelegramIdempotencyTTL
	}
	return &telegramDeliveryWorkerService{
		bot:            tgBot,
		userRepo:       userRepo,
		deliveryRepo:   deliveryRepo,
		formatter:      formatter,
		idempotencyTTL: idempotencyTTL,
		logger:         logger,
	}
}

func (s *telegramDeliveryWorkerService) DispatchNotification(ctx context.Context, messageID string, p payload.TelegramNotificationPayload) error {
	if err := p.Validate(); err != nil {
		return fmt.Errorf("%w: %v", domain_broker.ErrReject, err)
	}
	if s.formatter == nil {
		return errors.New("telegram dispatch: notification formatter is nil")
	}
	if s.bot == nil {
		return errors.New("telegram dispatch: bot client is nil")
	}

	formatted, err := s.formatter.Format(p.Event, p.Data)
	if err != nil {
		return fmt.Errorf("%w: %v", domain_broker.ErrReject, err)
	}

	// Fast stateless path: use pre-resolved (user_id, chat_id) targets without querying PostgreSQL.
	if len(p.Targets) > 0 {
		targets := make([]domain_repo.UserTelegramTarget, 0, len(p.Targets))
		for _, t := range p.Targets {
			chatID := t.ChatID
			targets = append(targets, domain_repo.UserTelegramTarget{
				UserID:         t.UserID,
				TelegramChatID: &chatID,
			})
		}
		return s.deliverTargets(ctx, messageID, formatted, targets)
	}

	if s.userRepo == nil {
		return errors.New("telegram dispatch: user repository is nil")
	}

	switch p.TargetType {
	case payload.TargetUsers:
		targets, err := s.userRepo.FindTelegramTargetsByIDs(ctx, p.TargetIDs)
		if err != nil {
			return fmt.Errorf("telegram dispatch: resolve user targets: %w", err)
		}
		return s.deliverTargets(ctx, messageID, formatted, targets)

	case payload.TargetGroups:
		targets, err := s.userRepo.FindTelegramTargetsByGroupIDs(ctx, p.TargetIDs)
		if err != nil {
			return fmt.Errorf("telegram dispatch: resolve group targets: %w", err)
		}
		return s.deliverTargets(ctx, messageID, formatted, targets)

	case payload.TargetBroadcast:
		return s.dispatchBroadcast(ctx, messageID, formatted)

	default:
		return fmt.Errorf("%w: unsupported target_type %q", domain_broker.ErrReject, p.TargetType)
	}
}

func (s *telegramDeliveryWorkerService) dispatchBroadcast(ctx context.Context, messageID string, formatted adapter.TelegramFormattedMessage) error {
	var afterUserID int64
	var firstTransientErr error

	for {
		targets, err := s.userRepo.FindAllTelegramTargets(ctx, afterUserID, telegramBroadcastBatchSize)
		if err != nil {
			return fmt.Errorf("telegram dispatch: list broadcast targets: %w", err)
		}
		if len(targets) == 0 {
			break
		}

		if err := s.deliverTargets(ctx, messageID, formatted, targets); err != nil {
			if errors.Is(err, domain_broker.ErrRetry) {
				return err
			}
			if firstTransientErr == nil {
				firstTransientErr = err
			}
		}

		nextAfter := targets[len(targets)-1].UserID
		if nextAfter <= afterUserID || len(targets) < telegramBroadcastBatchSize {
			break
		}
		afterUserID = nextAfter
	}

	return firstTransientErr
}

func (s *telegramDeliveryWorkerService) deliverTargets(
	ctx context.Context,
	messageID string,
	formatted adapter.TelegramFormattedMessage,
	targets []domain_repo.UserTelegramTarget,
) error {
	var firstTransientErr error

	for _, target := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if target.TelegramChatID == nil || *target.TelegramChatID == 0 {
			continue
		}

		useDedupe := s.deliveryRepo != nil && messageID != ""
		claimed := false
		if useDedupe {
			acquired, err := s.deliveryRepo.TryAcquireDelivery(ctx, messageID, target.UserID, defaultTelegramClaimTTL)
			if err != nil {
				// Fail-open on cache outage so temporary Redis glitches do not drop notifications.
				s.logger.Warnf("[TELEGRAM DISPATCH WARNING] failed to claim delivery idempotency for msg=%s user=%d: %v",
					messageID, target.UserID, err)
			} else if !acquired {
				continue
			} else {
				claimed = true
			}
		}

		sendCtx, cancelSend := context.WithTimeout(ctx, defaultTelegramSendCallTimeout)
		_, err := s.bot.SendMessage(sendCtx, &bot.SendMessageParams{
			ChatID:      *target.TelegramChatID,
			Text:        formatted.Text,
			ParseMode:   formatted.ParseMode,
			ReplyMarkup: formatted.ReplyMarkup,
		})
		cancelSend()

		if err == nil {
			if useDedupe {
				if markErr := s.deliveryRepo.MarkDelivered(ctx, messageID, target.UserID, s.idempotencyTTL); markErr != nil {
					s.logger.Warnf("[TELEGRAM DISPATCH WARNING] failed to record delivery idempotency for msg=%s user=%d: %v",
						messageID, target.UserID, markErr)
				}
			}
			continue
		}

		kind, retryAfter := tgInfra.ClassifyError(err)
		switch kind {
		case tgInfra.ErrorKindPermanentRecipient:
			s.logger.Infof("[TELEGRAM DISPATCH NOTICE] skipping user=%d chat=%d due to permanent Telegram error: %v",
				target.UserID, *target.TelegramChatID, err)
			if claimed {
				if markErr := s.deliveryRepo.MarkDelivered(ctx, messageID, target.UserID, s.idempotencyTTL); markErr != nil {
					s.logger.Warnf("[TELEGRAM DISPATCH WARNING] failed to mark permanent skip for msg=%s user=%d: %v",
						messageID, target.UserID, markErr)
				}
			}
		case tgInfra.ErrorKindRateLimit:
			if claimed {
				s.releaseClaim(ctx, messageID, target.UserID)
			}
			return fmt.Errorf("%w: telegram rate limit (retry_after=%v) for user=%d: %v",
				domain_broker.ErrRetry, retryAfter, target.UserID, err)
		default:
			if claimed {
				s.releaseClaim(ctx, messageID, target.UserID)
			}
			s.logger.Errorf("[TELEGRAM DISPATCH ERROR] transient send failure for user=%d chat=%d: %v",
				target.UserID, *target.TelegramChatID, err)
			if firstTransientErr == nil {
				firstTransientErr = err
			}
		}
	}

	return firstTransientErr
}

func (s *telegramDeliveryWorkerService) releaseClaim(ctx context.Context, messageID string, userID int64) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultTelegramReleaseTimeout)
	defer cancel()
	if err := s.deliveryRepo.ReleaseDelivery(releaseCtx, messageID, userID); err != nil {
		s.logger.Warnf("[TELEGRAM DISPATCH WARNING] failed to release delivery claim for msg=%s user=%d: %v",
			messageID, userID, err)
	}
}
