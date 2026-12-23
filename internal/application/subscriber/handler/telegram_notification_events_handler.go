package handler

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *telegramNotificationHandler) OnFriendRequestSent(ctx context.Context, ev event.FriendRequestSent) error {
	senderName, senderAvatarID := h.resolver.resolveUserProfile(ctx, ev.RequesterUserID)
	senderID := ev.RequesterUserID
	h.sendToUser(ctx, ev.ReceiverUserID, &senderID, payload.NotificationEventFriendRequestReceived, payload.FriendRequestReceivedData{
		RequestID:      ev.RequestID,
		SenderID:       strconv.FormatInt(ev.RequesterUserID, 10),
		SenderName:     senderName,
		SenderAvatarID: senderAvatarID,
		CreatedAt:      ev.OccurredAt(),
	})
	return nil
}

func (h *telegramNotificationHandler) OnFriendRequestResponded(ctx context.Context, ev event.FriendRequestResponded) error {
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
	h.sendToUser(ctx, ev.RequesterUserID, &responderID, payload.NotificationEventFriendRequestResponded, payload.FriendRequestRespondedData{
		RequestID:         ev.RequestID,
		ResponderID:       strconv.FormatInt(ev.ResponderUserID, 10),
		ResponderAvatarID: responderAvatarID,
		ResponderName:     responderName,
		Status:            status,
		RespondedAt:       ev.OccurredAt(),
	})
	return nil
}

func (h *telegramNotificationHandler) OnGroupInviteSent(ctx context.Context, ev event.GroupInviteSent) error {
	senderID := ev.SenderUserID
	h.sendToUser(
		ctx,
		ev.RecipientUserID,
		&senderID,
		payload.NotificationEventGroupInviteReceived,
		h.resolver.resolveGroupInviteReceivedData(ctx, ev),
	)
	return nil
}

func (h *telegramNotificationHandler) OnGroupAnnouncementCreated(ctx context.Context, ev event.GroupAnnouncementCreated) error {
	if len(ev.RecipientUserIDs) == 0 {
		return nil
	}

	ownerID := ev.OwnerUserID
	h.sendToGroup(
		ctx,
		ev.GroupID,
		&ownerID,
		ev.RecipientUserIDs,
		payload.NotificationEventGroupAnnouncement,
		h.resolver.resolveGroupAnnouncementData(ctx, ev),
	)
	return nil
}

func (h *telegramNotificationHandler) OnSettlementCreated(ctx context.Context, ev event.SettlementCreated) error {
	groupName := ev.GroupTitle
	if groupName == "" {
		groupName = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	fromName := ev.FromUserName
	if fromName == "" {
		fromName, _ = h.resolver.resolveUserProfile(ctx, ev.FromUserID)
	}
	toName := ev.ToUserName
	if toName == "" {
		toName, _ = h.resolver.resolveUserProfile(ctx, ev.ToUserID)
	}

	actorID := ev.FromUserID
	h.sendToUser(ctx, ev.ToUserID, &actorID, payload.NotificationEventSettlementPaid, payload.SettlementPaidData{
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
	return nil
}

func (h *telegramNotificationHandler) OnSettlementDebtReminderDue(ctx context.Context, ev event.SettlementDebtReminderDue) error {
	h.sendToUser(ctx, ev.DebtorUserID, nil, payload.NotificationEventSettlementDebtReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.AmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
	return nil
}

func (h *telegramNotificationHandler) OnSettlementReviewReminderDue(ctx context.Context, ev event.SettlementReviewReminderDue) error {
	h.sendToUser(ctx, ev.CreditorUserID, nil, payload.NotificationEventSettlementReviewReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.PendingAmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
	return nil
}

func (h *telegramNotificationHandler) OnPollCreated(ctx context.Context, ev event.PollCreated) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	creatorName := ev.CreatorName
	if creatorName == "" {
		creatorName, _ = h.resolver.resolveUserProfile(ctx, ev.CreatorUserID)
	}

	creatorID := ev.CreatorUserID
	h.sendToGroup(ctx, ev.GroupID, &creatorID, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{
		PollID:      ev.PollID,
		GroupID:     ev.GroupID,
		GroupName:   groupTitle,
		CreatorID:   strconv.FormatInt(ev.CreatorUserID, 10),
		CreatorName: creatorName,
		Question:    ev.Question,
		Options:     ev.Options,
		ExpiresAt:   ev.ExpiresAt,
	})
	return nil
}

func (h *telegramNotificationHandler) OnAdminReportReviewed(ctx context.Context, ev event.AdminReportReviewed) error {
	if ev.Status != enum.ReportStatusResolved || ev.ReporterUserID == nil || *ev.ReporterUserID <= 0 {
		return nil
	}

	reporterID := *ev.ReporterUserID
	adminName := ev.ReviewerName
	if adminName == "" {
		adminName, _ = h.resolver.resolveUserProfile(ctx, ev.ReviewerUserID)
	}
	reviewerID := ev.ReviewerUserID

	h.sendToUser(ctx, reporterID, &reviewerID, payload.NotificationEventAdminReportAnswered, payload.AdminReportAnsweredData{
		ReportID:   ev.ReportID,
		UserID:     strconv.FormatInt(reporterID, 10),
		Subject:    string(ev.Reason),
		Answer:     ev.Response,
		AdminName:  adminName,
		AnsweredAt: ev.OccurredAt(),
	})
	return nil
}

func (h *telegramNotificationHandler) OnGroupPremiumExpiring(ctx context.Context, ev event.GroupPremiumExpiring) error {
	if len(ev.RecipientUserIDs) == 0 {
		return nil
	}
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	h.sendToGroup(ctx, ev.GroupID, nil, ev.RecipientUserIDs, payload.NotificationEventGroupPremiumExpiring, payload.GroupPremiumExpiringData{
		GroupID:          ev.GroupID,
		GroupName:        groupTitle,
		OwnerID:          strconv.FormatInt(ev.OwnerUserID, 10),
		PremiumStartedAt: ev.PremiumStartedAt,
		PremiumUntil:     ev.PremiumUntil,
		RemainingHours:   ev.RemainingHours,
		RemainingDays:    ev.RemainingDays,
		TotalDays:        ev.TotalDays,
		DetectedAt:       ev.OccurredAt(),
	})
	return nil
}

func (h *telegramNotificationHandler) OnUserAppReviewReminderDue(ctx context.Context, ev event.UserAppReviewReminderDue) error {
	h.sendToUser(ctx, ev.UserID, nil, payload.NotificationEventUserAppReviewReminder, payload.UserAppReviewReminderData{
		UserID:         strconv.FormatInt(ev.UserID, 10),
		UserName:       ev.UserName,
		RegisteredDays: ev.RegisteredDays,
		RegisteredAt:   ev.RegisteredAt,
		ReviewURL:      ev.ReviewURL,
		SentAt:         ev.OccurredAt(),
	})
	return nil
}

func (h *telegramNotificationHandler) OnSettlementDongReminderDue(ctx context.Context, ev event.SettlementDongReminderDue) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	creditorName := ev.CreditorName
	if creditorName == "" {
		creditorName, _ = h.resolver.resolveUserProfile(ctx, ev.CreditorID)
	}
	h.sendToUser(ctx, ev.DebtorUserID, nil, payload.NotificationEventSettlementDongReminder, payload.SettlementDongReminderData{
		GroupID:       ev.GroupID,
		GroupName:     groupTitle,
		DebtorID:      strconv.FormatInt(ev.DebtorUserID, 10),
		CreditorID:    strconv.FormatInt(ev.CreditorID, 10),
		CreditorName:  creditorName,
		AmountToman:   ev.AmountToman,
		ReminderCount: ev.ReminderCount,
		DeadlineAt:    ev.DeadlineAt,
	})
	return nil
}
