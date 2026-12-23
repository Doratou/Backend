package handler

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandler) OnAdminReportReviewed(ctx context.Context, ev event.AdminReportReviewed) error {
	if ev.Status != enum.ReportStatusResolved || ev.ReporterUserID == nil || *ev.ReporterUserID <= 0 {
		return nil
	}

	reporterID := *ev.ReporterUserID
	adminName := ev.ReviewerName
	if adminName == "" {
		adminName, _ = h.resolver.resolveUserProfile(ctx, ev.ReviewerUserID)
	}
	reviewerID := ev.ReviewerUserID

	return h.notifSvc.DispatchToUser(ctx, reporterID, &reviewerID, nil, payload.NotificationEventAdminReportAnswered, payload.AdminReportAnsweredData{
		ReportID:   ev.ReportID,
		UserID:     strconv.FormatInt(reporterID, 10),
		Subject:    string(ev.Reason),
		Answer:     ev.Response,
		AdminName:  adminName,
		AnsweredAt: ev.OccurredAt(),
	})
}

func (h *notificationHandler) OnTokenPriceUpdated(ctx context.Context, ev event.TokenPriceUpdated) error {
	if ev.NewPriceToman == ev.OldPriceToman {
		return nil
	}

	adminID := ev.AdminUserID
	return h.notifSvc.Broadcast(ctx, &adminID, payload.NotificationEventTokenPriceUpdated, payload.TokenPriceUpdatedData{
		NewPriceToman: ev.NewPriceToman,
		OldPriceToman: ev.OldPriceToman,
		UpdatedAt:     ev.OccurredAt(),
	})
}

func (h *notificationHandler) OnHamyarTripSuggestionReady(ctx context.Context, ev event.HamyarTripSuggestionReady) error {
	groupID := ev.GroupID
	return h.notifSvc.DispatchToUser(ctx, ev.UserID, nil, &groupID, payload.NotificationEventHamyarTripSuggestionReady, payload.HamyarTripSuggestionReadyData{
		SuggestionID: ev.SuggestionID,
		GroupID:      ev.GroupID,
		CityName:     ev.CityName,
		Status:       string(ev.Status),
		ErrorMessage: ev.ErrorMessage,
		CompletedAt:  ev.OccurredAt(),
	})
}

func (h *notificationHandler) OnUserAppReviewReminderDue(ctx context.Context, ev event.UserAppReviewReminderDue) error {
	return h.notifSvc.DispatchToUser(ctx, ev.UserID, nil, nil, payload.NotificationEventUserAppReviewReminder, payload.UserAppReviewReminderData{
		UserID:         strconv.FormatInt(ev.UserID, 10),
		UserName:       ev.UserName,
		RegisteredDays: ev.RegisteredDays,
		RegisteredAt:   ev.RegisteredAt,
		ReviewURL:      ev.ReviewURL,
		SentAt:         ev.OccurredAt(),
	})
}
