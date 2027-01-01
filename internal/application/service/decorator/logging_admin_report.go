package decorator

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type adminreportLogging struct {
	adapter.AdminReportService
	log domainlogger.Logger
}

func NewAdminReportLoggingDecorator(next adapter.AdminReportService, log domainlogger.Logger) adapter.AdminReportService {
	return &adminreportLogging{AdminReportService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "admin_report.service"))}
}

func (s *adminreportLogging) CreateReport(ctx context.Context, reporterUserID int64, req dto.CreateReportRequest) (result0 *dto.ReportResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("reporter_user_id", reporterUserID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AdminReportService.CreateReport(ctx, reporterUserID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "admin_report.create_report"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *adminreportLogging) UpdateMyPendingReport(ctx context.Context, id int64, userID int64, req dto.UpdateReportRequest) (result0 *dto.ReportResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("id", id), domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AdminReportService.UpdateMyPendingReport(ctx, id, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "admin_report.update_my_pending_report"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *adminreportLogging) CancelMyReport(ctx context.Context, id int64, userID int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("id", id), domainlogger.Any("user_id", userID)}
	started := time.Now()
	err = s.AdminReportService.CancelMyReport(ctx, id, userID)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "admin_report.cancel_my_report"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *adminreportLogging) ReviewReport(ctx context.Context, id int64, reviewerUserID int64, req dto.ReviewReportRequest) (result0 *dto.ReportResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("id", id), domainlogger.Any("reviewer_user_id", reviewerUserID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AdminReportService.ReviewReport(ctx, id, reviewerUserID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "admin_report.review_report"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *adminreportLogging) DeleteReport(ctx context.Context, id int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("id", id)}
	started := time.Now()
	err = s.AdminReportService.DeleteReport(ctx, id)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "admin_report.delete_report"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *adminreportLogging) RestoreReport(ctx context.Context, id int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("id", id)}
	started := time.Now()
	err = s.AdminReportService.RestoreReport(ctx, id)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "admin_report.restore_report"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *adminreportLogging) HardDeleteReport(ctx context.Context, id int64) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("id", id)}
	started := time.Now()
	err = s.AdminReportService.HardDeleteReport(ctx, id)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "admin_report.hard_delete_report"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
