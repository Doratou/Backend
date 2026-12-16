package handler

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandler) OnFriendRequestSent(ctx context.Context, ev event.FriendRequestSent) error {
	senderName, senderAvatarID := h.resolver.resolveUserProfile(ctx, ev.RequesterUserID)
	senderID := ev.RequesterUserID
	return h.notifSvc.DispatchToUser(ctx, ev.ReceiverUserID, &senderID, nil, payload.NotificationEventFriendRequestReceived, payload.FriendRequestReceivedData{
		RequestID:      ev.RequestID,
		SenderID:       strconv.FormatInt(ev.RequesterUserID, 10),
		SenderName:     senderName,
		SenderAvatarID: senderAvatarID,
		CreatedAt:      ev.OccurredAt(),
	})
}

func (h *notificationHandler) OnFriendRequestResponded(ctx context.Context, ev event.FriendRequestResponded) error {
	var status string
	switch ev.Status {
	case enum.FriendshipStatusAccepted:
		status = "accepted"
	case enum.FriendshipStatusRejected:
		status = "rejected"
	default:
		return nil
	}

	responderName, responderAvatarID := h.resolver.resolveUserProfile(ctx, ev.ResponderUserID)
	responderID := ev.ResponderUserID
	return h.notifSvc.DispatchToUser(ctx, ev.RequesterUserID, &responderID, nil, payload.NotificationEventFriendRequestResponded, payload.FriendRequestRespondedData{
		RequestID:         ev.RequestID,
		ResponderID:       strconv.FormatInt(ev.ResponderUserID, 10),
		ResponderAvatarID: responderAvatarID,
		ResponderName:     responderName,
		Status:            status,
		RespondedAt:       ev.OccurredAt(),
	})
}
