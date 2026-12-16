package subscriber

import (
	"context"
	"errors"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandlers) onGroupMemberLeft(ctx context.Context, ev event.GroupMemberLeft) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
	}
	targetName, _ := h.resolveUserProfile(ctx, ev.TargetUserID)

	data := payload.GroupMemberLeftData{
		GroupID:   ev.GroupID,
		GroupName: groupTitle,
		UserID:    strconv.FormatInt(ev.TargetUserID, 10),
		UserName:  targetName,
		Reason:    ev.Reason,
		LeftAt:    ev.OccurredAt(),
	}

	actorID := ev.ActorUserID
	errGroup := h.notifSvc.DispatchToGroup(ctx, ev.GroupID, &actorID, nil, payload.NotificationEventGroupMemberLeft, data)

	if ev.Reason == "kicked" && ev.TargetUserID > 0 {
		groupID := ev.GroupID
		errUser := h.notifSvc.DispatchToUser(ctx, ev.TargetUserID, &actorID, &groupID, payload.NotificationEventGroupMemberLeft, data)
		return errors.Join(errGroup, errUser)
	}

	return errGroup
}

func (h *notificationHandlers) onGroupInviteSent(ctx context.Context, ev event.GroupInviteSent) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
	}
	senderName, senderAvatarID := h.resolveUserProfile(ctx, ev.SenderUserID)

	groupID := ev.GroupID
	senderID := ev.SenderUserID
	return h.notifSvc.DispatchToUser(ctx, ev.RecipientUserID, &senderID, &groupID, payload.NotificationEventGroupInviteReceived, payload.GroupInviteReceivedData{
		InviteID:       ev.InviteID,
		GroupID:        ev.GroupID,
		GroupName:      groupTitle,
		SenderID:       strconv.FormatInt(ev.SenderUserID, 10),
		SenderName:     senderName,
		SenderAvatarID: senderAvatarID,
		InvitedAt:      ev.OccurredAt(),
	})
}

func (h *notificationHandlers) onGroupMemberJoined(ctx context.Context, ev event.GroupMemberJoined) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
	}
	userName := ev.UserName
	if userName == "" {
		userName, _ = h.resolveUserProfile(ctx, ev.UserID)
	}

	userID := ev.UserID
	return h.notifSvc.DispatchToGroup(ctx, ev.GroupID, &userID, nil, payload.NotificationEventGroupMemberJoined, payload.GroupMemberJoinedData{
		GroupID:   ev.GroupID,
		GroupName: groupTitle,
		UserID:    strconv.FormatInt(ev.UserID, 10),
		UserName:  userName,
		JoinedAt:  ev.OccurredAt(),
	})
}
