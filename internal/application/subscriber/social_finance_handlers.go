package subscriber

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandlers) onFriendRequestSent(ctx context.Context, ev event.FriendRequestSent) error {
	senderName, senderAvatarID := h.resolveUserProfile(ctx, ev.RequesterUserID)
	senderID := ev.RequesterUserID
	return h.notifSvc.DispatchToUser(ctx, ev.ReceiverUserID, &senderID, nil, payload.NotificationEventFriendRequestReceived, payload.FriendRequestReceivedData{
		RequestID:      ev.RequestID,
		SenderID:       strconv.FormatInt(ev.RequesterUserID, 10),
		SenderName:     senderName,
		SenderAvatarID: senderAvatarID,
		CreatedAt:      ev.OccurredAt(),
	})
}

func (h *notificationHandlers) onFriendRequestResponded(ctx context.Context, ev event.FriendRequestResponded) error {
	var status string
	switch ev.Status {
	case enum.FriendshipStatusAccepted:
		status = "accepted"
	case enum.FriendshipStatusRejected:
		status = "rejected"
	default:
		return nil
	}

	responderName, responderAvatarID := h.resolveUserProfile(ctx, ev.ResponderUserID)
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

func (h *notificationHandlers) onSettlementCreated(ctx context.Context, ev event.SettlementCreated) error {
	groupName := ev.GroupTitle
	if groupName == "" {
		groupName = h.resolveGroupTitle(ctx, ev.GroupID)
	}

	fromName := ev.FromUserName
	if fromName == "" {
		fromName, _ = h.resolveUserProfile(ctx, ev.FromUserID)
	}
	toName := ev.ToUserName
	if toName == "" {
		toName, _ = h.resolveUserProfile(ctx, ev.ToUserID)
	}

	actorID := ev.FromUserID
	groupID := ev.GroupID
	return h.notifSvc.DispatchToUser(ctx, ev.ToUserID, &actorID, &groupID, payload.NotificationEventSettlementPaid, payload.SettlementPaidData{
		SettlementID: ev.SettlementID,
		GroupID:      ev.GroupID,
		GroupName:    groupName,
		DebtorID:     strconv.FormatInt(ev.FromUserID, 10),
		DebtorName:   fromName,
		CreditorID:   strconv.FormatInt(ev.ToUserID, 10),
		CreditorName: toName,
		AmountToman:  ev.AmountToman,
		SettledAt:    ev.OccurredAt(),
	})
}
