package handler

import (
	"github.com/Doratou/Backend/internal/application/adapter"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

// NotificationHandler processes domain events to persist in-app notifications and push WebSocket updates.
type NotificationHandler struct {
	notifSvc adapter.NotificationService
	resolver targetResolver
}

// NewNotificationHandler creates a NotificationHandler backed by notifSvc and target lookup repositories.
func NewNotificationHandler(
	notifSvc adapter.NotificationService,
	groupRepo domain_db.GroupRepository,
	userRepo domain_db.UserRepository,
) *NotificationHandler {
	return &NotificationHandler{
		notifSvc: notifSvc,
		resolver: targetResolver{
			groupRepo: groupRepo,
			userRepo:  userRepo,
		},
	}
}
