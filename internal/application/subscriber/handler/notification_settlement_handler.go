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
