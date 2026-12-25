package handler

import (
	"context"
	"log"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

// TelegramHandler reacts to selected domain events and forwards notification payloads
// onto the Telegram RabbitMQ queue non-fatally.
type telegramNotificationHandler struct {
	tgSvc    adapter.TelegramNotificationPublisher
	resolver targetResolver
}

// NewTelegramNotificationHandler creates a TelegramHandler backed by tgSvc and target lookup repositories.
func NewTelegramNotificationHandler(
	tgSvc adapter.TelegramNotificationPublisher,
	groupRepo domain_db.GroupRepository,
	userRepo domain_db.UserRepository,
) *telegramNotificationHandler {
	return &telegramNotificationHandler{
		tgSvc: tgSvc,
		resolver: targetResolver{
			groupRepo: groupRepo,
			userRepo:  userRepo,
		},
	}
}

func (h *telegramNotificationHandler) sendToUser(
	ctx context.Context,
	recipientID int64,
	actorID *int64,
	ev payload.NotificationEvent,
	data any,
) {
	if err := h.tgSvc.DispatchToUser(ctx, recipientID, actorID, ev, data); err != nil {
		log.Printf("[TELEGRAM SUBSCRIBER WARNING] dispatch user event %q failed (user=%d): %v", ev, recipientID, err)
	}
}

func (h *telegramNotificationHandler) sendToGroup(
	ctx context.Context,
	groupID int64,
	actorID *int64,
	recipientUserIDs []int64,
	ev payload.NotificationEvent,
	data any,
) {
	if err := h.tgSvc.DispatchToGroup(ctx, groupID, actorID, recipientUserIDs, ev, data); err != nil {
		log.Printf("[TELEGRAM SUBSCRIBER WARNING] dispatch group event %q failed (group=%d): %v", ev, groupID, err)
	}
}
