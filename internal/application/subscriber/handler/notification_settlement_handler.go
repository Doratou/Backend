package handler

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandler) OnSettlementCreated(ctx context.Context, ev event.SettlementCreated) error {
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

func (h *notificationHandler) OnSettlementDebtReminderDue(ctx context.Context, ev event.SettlementDebtReminderDue) error {
	groupID := ev.GroupID
	return h.notifSvc.DispatchToUser(ctx, ev.DebtorUserID, nil, &groupID, payload.NotificationEventSettlementDebtReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.AmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
}

func (h *notificationHandler) OnSettlementReviewReminderDue(ctx context.Context, ev event.SettlementReviewReminderDue) error {
	groupID := ev.GroupID
	return h.notifSvc.DispatchToUser(ctx, ev.CreditorUserID, nil, &groupID, payload.NotificationEventSettlementReviewReminder, payload.SettlementReminderData{
		GroupID:     ev.GroupID,
		GroupName:   ev.GroupTitle,
		AmountToman: ev.PendingAmountToman,
		DeadlineAt:  ev.DeadlineAt,
	})
}

func (h *notificationHandler) OnSettlementDongReminderDue(ctx context.Context, ev event.SettlementDongReminderDue) error {
	groupID := ev.GroupID
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	creditorName := ev.CreditorName
	if creditorName == "" {
		creditorName, _ = h.resolver.resolveUserProfile(ctx, ev.CreditorID)
	}
	return h.notifSvc.DispatchToUser(ctx, ev.DebtorUserID, nil, &groupID, payload.NotificationEventSettlementDongReminder, payload.SettlementDongReminderData{
		GroupID:       ev.GroupID,
		GroupName:     groupTitle,
		DebtorID:      strconv.FormatInt(ev.DebtorUserID, 10),
		CreditorID:    strconv.FormatInt(ev.CreditorID, 10),
		CreditorName:  creditorName,
		AmountToman:   ev.AmountToman,
		ReminderCount: ev.ReminderCount,
		DeadlineAt:    ev.DeadlineAt,
	})
}
