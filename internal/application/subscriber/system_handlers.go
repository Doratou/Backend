package subscriber

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandlers) onAdminReportReviewed(ctx context.Context, ev event.AdminReportReviewed) error {
	if !isTerminalReportStatus(ev.Status) || ev.ReporterUserID == nil || *ev.ReporterUserID <= 0 {
		return nil
	}

	reporterID := *ev.ReporterUserID
	adminName := ev.ReviewerName
	if adminName == "" {
		adminName, _ = h.resolveUserProfile(ctx, ev.ReviewerUserID)
	}
	reviewerID := ev.ReviewerUserID

	return h.notifSvc.DispatchToUser(ctx, reporterID, &reviewerID, nil, payload.WSEventAdminReportAnswered, payload.AdminReportAnsweredData{
		ReportID:   ev.ReportID,
		UserID:     strconv.FormatInt(reporterID, 10),
		Subject:    string(ev.Reason),
		Answer:     ev.Response,
		AdminName:  adminName,
		AnsweredAt: ev.OccurredAt(),
	})
}

func (h *notificationHandlers) onTokenPriceUpdated(ctx context.Context, ev event.TokenPriceUpdated) error {
	if ev.NewPriceToman == ev.OldPriceToman {
		return nil
	}

	adminID := ev.AdminUserID
	return h.notifSvc.Broadcast(ctx, &adminID, payload.WSEventTokenPriceUpdated, payload.TokenPriceUpdatedData{
		NewPriceToman: ev.NewPriceToman,
		OldPriceToman: ev.OldPriceToman,
		UpdatedAt:     ev.OccurredAt(),
	})
}

func isTerminalReportStatus(status enum.ReportStatus) bool {
	return status == enum.ReportStatusResolved || status == enum.ReportStatusRejected || status == enum.ReportStatusDismissed
}
