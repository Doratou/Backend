package handler

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *TelegramHandler) OnFriendRequestSent(ctx context.Context, ev event.FriendRequestSent) error {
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

func (h *TelegramHandler) OnFriendRequestResponded(ctx context.Context, ev event.FriendRequestResponded) error {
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

func (h *TelegramHandler) OnGroupAnnouncementCreated(ctx context.Context, ev event.GroupAnnouncementCreated) error {
	if len(ev.RecipientUserIDs) == 0 {
		return nil
	}

	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	senderName := ev.OwnerName
	if senderName == "" {
		senderName = "Group Owner"
	}

	ownerID := ev.OwnerUserID
	h.sendToGroup(ctx, ev.GroupID, &ownerID, ev.RecipientUserIDs, payload.NotificationEventGroupAnnouncement, payload.GroupAnnouncementData{
		GroupID:    ev.GroupID,
		GroupName:  groupTitle,
		SenderID:   strconv.FormatInt(ev.OwnerUserID, 10),
		SenderName: senderName,
		Title:      ev.Title,
		Message:    ev.Message,
		SentAt:     ev.OccurredAt(),
	})
	return nil
}

func (h *TelegramHandler) OnSettlementCreated(ctx context.Context, ev event.SettlementCreated) error {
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

func (h *TelegramHandler) OnSettlementDebtReminderDue(ctx context.Context, ev event.SettlementDebtReminderDue) error {
	h.sendToUser(ctx, ev.DebtorUserID, nil, payload.NotificationEventSettlementDebtReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.AmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
	return nil
}

func (h *TelegramHandler) OnSettlementReviewReminderDue(ctx context.Context, ev event.SettlementReviewReminderDue) error {
	h.sendToUser(ctx, ev.CreditorUserID, nil, payload.NotificationEventSettlementReviewReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.PendingAmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
	return nil
}

func (h *TelegramHandler) OnPollCreated(ctx context.Context, ev event.PollCreated) error {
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

func (h *TelegramHandler) OnAdminReportReviewed(ctx context.Context, ev event.AdminReportReviewed) error {
	if !ev.Status.IsTerminal() || ev.ReporterUserID == nil || *ev.ReporterUserID <= 0 {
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
