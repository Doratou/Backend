package handler

import (
	"context"
	"errors"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandler) OnGroupInviteSent(ctx context.Context, ev event.GroupInviteSent) error {
	groupID := ev.GroupID
	senderID := ev.SenderUserID
	return h.notifSvc.DispatchToUser(
		ctx,
		ev.RecipientUserID,
		&senderID,
		&groupID,
		payload.NotificationEventGroupInviteReceived,
		h.resolver.resolveGroupInviteReceivedData(ctx, ev),
	)
}

func (h *notificationHandler) OnGroupMemberJoined(ctx context.Context, ev event.GroupMemberJoined) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	userName := ev.UserName
	if userName == "" {
		userName, _ = h.resolver.resolveUserProfile(ctx, ev.UserID)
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

func (h *notificationHandler) OnGroupMemberLeft(ctx context.Context, ev event.GroupMemberLeft) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	targetName, _ := h.resolver.resolveUserProfile(ctx, ev.TargetUserID)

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

func (h *notificationHandler) OnGroupAnnouncementCreated(ctx context.Context, ev event.GroupAnnouncementCreated) error {
	if len(ev.RecipientUserIDs) == 0 {
		return nil
	}

	ownerID := ev.OwnerUserID
	return h.notifSvc.DispatchToGroup(
		ctx,
		ev.GroupID,
		&ownerID,
		ev.RecipientUserIDs,
		payload.NotificationEventGroupAnnouncement,
		h.resolver.resolveGroupAnnouncementData(ctx, ev),
	)
}

func (h *notificationHandler) OnGroupPremiumExpiring(ctx context.Context, ev event.GroupPremiumExpiring) error {
	if len(ev.RecipientUserIDs) == 0 {
		return nil
	}
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	return h.notifSvc.DispatchToGroup(
		ctx,
		ev.GroupID,
		nil,
		ev.RecipientUserIDs,
		payload.NotificationEventGroupPremiumExpiring,
		payload.GroupPremiumExpiringData{
			GroupID:          ev.GroupID,
			GroupName:        groupTitle,
			OwnerID:          strconv.FormatInt(ev.OwnerUserID, 10),
			PremiumStartedAt: ev.PremiumStartedAt,
			PremiumUntil:     ev.PremiumUntil,
			RemainingHours:   ev.RemainingHours,
			RemainingDays:    ev.RemainingDays,
			TotalDays:        ev.TotalDays,
			DetectedAt:       ev.OccurredAt(),
		},
	)
}
