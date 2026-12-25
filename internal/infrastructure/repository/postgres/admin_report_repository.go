package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type adminReportRepository struct {
	db database.Database
}

func NewAdminReportRepository(db database.Database) domain_repo.AdminReportRepository {
	return &adminReportRepository{db: db}
}

func (r *adminReportRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx).Session(&gorm.Session{Logger: logger.Discard})
}

func (r *adminReportRepository) Create(ctx context.Context, report *entity.AdminReport) error {
	return reportPersistenceError(r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit(clause.Associations).Create(report).Error; err != nil {
			return err
		}
		if report.Screenshot == nil {
			return nil
		}
		report.Screenshot.ReportID = report.ID
		return tx.Create(report.Screenshot).Error
	}))
}

func (r *adminReportRepository) FindByID(ctx context.Context, id int64) (*entity.AdminReport, error) {
	var report entity.AdminReport
	db := r.getDB(ctx)

	err := db.Where("id = ?", id).First(&report).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrReportNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &report, nil
}

func preloadReportRelations(db *gorm.DB) *gorm.DB {
	return db.
		Preload("ReporterUser").
		Preload("ReportedUser").
		Preload("ReportedGroup").
		Preload("ReviewedByUser").
		Preload("Screenshot", func(query *gorm.DB) *gorm.DB {
			return query.Select("report_id, mime_type, octet_length(content) AS size_bytes")
		})
}

func (r *adminReportRepository) FindByIDWithRelations(ctx context.Context, id int64) (*entity.AdminReport, error) {
	var report entity.AdminReport
	db := r.getDB(ctx)

	err := preloadReportRelations(db).
		Where("id = ?", id).
		First(&report).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrReportNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &report, nil
}

func (r *adminReportRepository) FindAll(ctx context.Context, filter domain_repo.ReportFilter, limit, offset int) ([]*entity.AdminReport, int64, error) {
	var reports []*entity.AdminReport
	var total int64
	db := r.getDB(ctx).Model(&entity.AdminReport{})

	if filter.ID != nil {
		db = db.Where("id = ?", *filter.ID)
	}
	if filter.Type != nil {
		db = db.Where("report_type = ?", *filter.Type)
	}
	if filter.Status != nil && *filter.Status != "" {
		db = db.Where("status = ?", *filter.Status)
	}
	if filter.Reason != nil && *filter.Reason != "" {
		db = db.Where("reason = ?", *filter.Reason)
	}
	if filter.ReporterUserID != nil {
		db = db.Where("reporter_user_id = ?", *filter.ReporterUserID)
	}
	if filter.ReportedUserID != nil {
		db = db.Where("reported_user_id = ?", *filter.ReportedUserID)
	}
	if filter.ReportedGroupID != nil {
		db = db.Where("reported_group_id = ?", *filter.ReportedGroupID)
	}
	if filter.ReviewedByUserID != nil {
		db = db.Where("reviewed_by_user_id = ?", *filter.ReviewedByUserID)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + search + "%"
		db = db.Where("description ILIKE ? OR response ILIKE ?", pattern, pattern)
	}
	if filter.FromDate != nil {
		db = db.Where("created_at >= ?", *filter.FromDate)
	}
	if filter.ToDate != nil {
		db = db.Where("created_at < ?", *filter.ToDate)
	}

	// Count matching records before pagination
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}

	// Sanitize OrderBy to prevent SQL injection
	orderCol := "created_at"
	switch strings.ToLower(filter.OrderBy) {
	case "id":
		orderCol = "id"
	case "status":
		orderCol = "status"
	case "reason":
		orderCol = "reason"
	case "updated_at":
		orderCol = "updated_at"
	case "resolved_at":
		orderCol = "resolved_at"
	default:
		orderCol = "created_at"
	}

	direction := "DESC"
	if !filter.OrderDesc {
		direction = "ASC"
	}
	db = db.Order(fmt.Sprintf("%s %s NULLS LAST", orderCol, direction)).Order("id " + direction)

	if limit > 0 {
		db = db.Limit(limit)
	}
	if offset > 0 {
		db = db.Offset(offset)
	}

	err := preloadReportRelations(db).
		Find(&reports).Error

	if err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	return reports, total, nil
}

func (r *adminReportRepository) findByColumn(ctx context.Context, column string, value int64, limit, offset int) ([]*entity.AdminReport, int64, error) {
	var reports []*entity.AdminReport
	var total int64
	db := r.getDB(ctx).Model(&entity.AdminReport{}).Where(column+" = ?", value)

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}

	db = db.Order("created_at DESC, id DESC")
	if limit > 0 {
		db = db.Limit(limit)
	}
	if offset > 0 {
		db = db.Offset(offset)
	}

	err := preloadReportRelations(db).
		Find(&reports).Error

	if err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	return reports, total, nil
}

func (r *adminReportRepository) FindByReporter(ctx context.Context, reporterUserID int64, limit, offset int) ([]*entity.AdminReport, int64, error) {
	return r.findByColumn(ctx, "reporter_user_id", reporterUserID, limit, offset)
}

func (r *adminReportRepository) FindByReportedUser(ctx context.Context, reportedUserID int64, limit, offset int) ([]*entity.AdminReport, int64, error) {
	return r.findByColumn(ctx, "reported_user_id", reportedUserID, limit, offset)
}

func (r *adminReportRepository) FindByReportedGroup(ctx context.Context, groupID int64, limit, offset int) ([]*entity.AdminReport, int64, error) {
	return r.findByColumn(ctx, "reported_group_id", groupID, limit, offset)
}

func (r *adminReportRepository) UpdatePending(ctx context.Context, id, reporterID int64, edit domain_repo.ReportEdit) error {
	return reportPersistenceError(r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{"updated_at": time.Now().UTC()}
		if edit.Reason != nil {
			updates["reason"] = *edit.Reason
		}
		if edit.Description != nil {
			updates["description"] = *edit.Description
		}
		result := tx.Model(&entity.AdminReport{}).
			Where("id = ? AND reporter_user_id = ? AND status = ?", id, reporterID, enum.ReportStatusPending).
			Updates(updates)
		if err := reportMutationResult(result); err != nil {
			return err
		}
		if edit.RemoveScreenshot {
			return tx.Delete(&entity.ReportScreenshot{ReportID: id}).Error
		}
		if edit.Screenshot != nil {
			edit.Screenshot.ReportID = id
			return tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "report_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"mime_type", "content"}),
			}).Create(edit.Screenshot).Error
		}
		return nil
	}))
}

func (r *adminReportRepository) CancelPending(ctx context.Context, id, reporterID int64) error {
	result := r.getDB(ctx).Where("id = ? AND reporter_user_id = ? AND status = ?", id, reporterID, enum.ReportStatusPending).
		Delete(&entity.AdminReport{})
	return reportPersistenceError(reportMutationResult(result))
}

func (r *adminReportRepository) ResolvePending(ctx context.Context, id, reviewerID int64, response string, resolvedAt time.Time) error {
	result := r.getDB(ctx).Model(&entity.AdminReport{}).
		Where("id = ? AND status = ?", id, enum.ReportStatusPending).
		Updates(map[string]any{
			"status": enum.ReportStatusResolved, "reviewed_by_user_id": reviewerID,
			"response": response, "resolved_at": resolvedAt, "updated_at": resolvedAt,
		})
	return reportPersistenceError(reportMutationResult(result))
}

func reportMutationResult(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return exception.ErrReportAlreadyResolved
	}
	return nil
}

func (r *adminReportRepository) FindScreenshot(ctx context.Context, id int64) (*entity.ReportScreenshot, error) {
	var screenshot entity.ReportScreenshot
	err := r.getDB(ctx).Model(&screenshot).
		Select("admin_report_screenshots.report_id, admin_report_screenshots.mime_type, admin_report_screenshots.content").
		Joins("JOIN admin_reports r ON r.id = admin_report_screenshots.report_id AND r.deleted_at IS NULL").
		Where("admin_report_screenshots.report_id = ?", id).Take(&screenshot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, exception.ErrReportScreenshotNotFound
	}
	if err != nil {
		return nil, reportPersistenceError(err)
	}
	return &screenshot, nil
}

func (r *adminReportRepository) CountPendingByReporter(ctx context.Context, reporterID int64) (int64, error) {
	var count int64
	err := r.getDB(ctx).Model(&entity.AdminReport{}).
		Where("reporter_user_id = ? AND status = ?", reporterID, enum.ReportStatusPending).Count(&count).Error
	return count, reportPersistenceError(err)
}

func reportPersistenceError(err error) error {
	if err == nil {
		return nil
	}
	var app *exception.AppError
	if errors.As(err, &app) {
		return err
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "uq_admin_reports_pending_user", "uq_admin_reports_pending_group", "uq_admin_reports_pending_technical":
			return exception.ErrReportAlreadyPending
		}
	}
	return exception.Wrap(exception.ErrInternal, err)
}

func (r *adminReportRepository) DeleteByID(ctx context.Context, id int64) error {
	db := r.getDB(ctx)
	res := db.Where("id = ?", id).Delete(&entity.AdminReport{})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrReportNotFound
	}
	return nil
}

func (r *adminReportRepository) RestoreByID(ctx context.Context, id int64) error {
	db := r.getDB(ctx)
	res := db.Unscoped().Model(&entity.AdminReport{}).Where("id = ?", id).Update("deleted_at", nil)
	if res.Error != nil {
		return reportPersistenceError(res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrReportNotFound
	}
	return nil
}

func (r *adminReportRepository) HardDeleteByID(ctx context.Context, id int64) error {
	db := r.getDB(ctx)
	res := db.Unscoped().Where("id = ?", id).Delete(&entity.AdminReport{})
	if res.Error != nil {
		return exception.Wrap(exception.ErrInternal, res.Error)
	}
	if res.RowsAffected == 0 {
		return exception.ErrReportNotFound
	}
	return nil
}

func (r *adminReportRepository) CountByStatus(ctx context.Context) (map[enum.ReportStatus]int64, error) {
	db := r.getDB(ctx)

	type statusRow struct {
		Status enum.ReportStatus `gorm:"column:status"`
		Count  int64             `gorm:"column:count"`
	}

	var rows []statusRow
	err := db.Model(&entity.AdminReport{}).
		Select("status, count(*) as count").
		Group("status").
		Scan(&rows).Error

	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	result := map[enum.ReportStatus]int64{enum.ReportStatusPending: 0, enum.ReportStatusResolved: 0}

	for _, row := range rows {
		result[row.Status] = row.Count
	}

	return result, nil
}

func (r *adminReportRepository) ExistsByID(ctx context.Context, id int64) (bool, error) {
	db := r.getDB(ctx)
	var count int64
	if err := db.Model(&entity.AdminReport{}).Where("id = ?", id).Count(&count).Error; err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return count > 0, nil
}
