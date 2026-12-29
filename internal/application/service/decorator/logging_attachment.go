package decorator

import (
	"context"
	"io"
	"mime/multipart"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type attachmentLogging struct {
	adapter.AttachmentService
	log domainlogger.Logger
}

func NewAttachmentLoggingDecorator(next adapter.AttachmentService, log domainlogger.Logger) adapter.AttachmentService {
	return &attachmentLogging{AttachmentService: next, log: domainlogger.OrNop(log).With(domainlogger.String("component", "attachment.service"))}
}

func (s *attachmentLogging) CleanupExpiredUploads(ctx context.Context) (err error) {
	fields := []domainlogger.Field{}
	started := time.Now()
	err = s.AttachmentService.CleanupExpiredUploads(ctx)
	if err == nil {
		s.log.Debug(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.cleanup_expired_uploads"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) Upload(ctx context.Context, userID int64, fileHeader *multipart.FileHeader, req dto.UploadAttachmentRequest) (result0 *dto.AttachmentResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AttachmentService.Upload(ctx, userID, fileHeader, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.upload"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) CreatePresignedUpload(ctx context.Context, userID int64, req dto.PresignedUploadRequest) (result0 *dto.PresignedUploadResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AttachmentService.CreatePresignedUpload(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.create_presigned_upload"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) ConfirmPresignedUpload(ctx context.Context, userID int64, req dto.ConfirmPresignedUploadRequest) (result0 *dto.AttachmentResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AttachmentService.ConfirmPresignedUpload(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.confirm_presigned_upload"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) Delete(ctx context.Context, userID int64, id int64, hardDelete bool) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("id", id), domainlogger.Bool("hard_delete", hardDelete)}
	started := time.Now()
	err = s.AttachmentService.Delete(ctx, userID, id, hardDelete)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.delete"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) DownloadStream(ctx context.Context, id int64, requestingUserID *int64, role enum.UserRole) (result0 io.ReadCloser, result1 *dto.FileStreamMeta, err error) {
	fields := []domainlogger.Field{domainlogger.Any("id", id), domainlogger.Any("requesting_user_id", requestingUserID)}
	started := time.Now()
	result0, result1, err = s.AttachmentService.DownloadStream(ctx, id, requestingUserID, role)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.download_stream"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) UploadBatch(ctx context.Context, userID int64, files []*multipart.FileHeader, defaultType enum.AttachmentType, groupID, expenseID, settlementID *int64, isPublic *bool) (result0 *dto.BatchUploadResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Any("group_id", groupID), domainlogger.Any("expense_id", expenseID), domainlogger.Any("settlement_id", settlementID)}
	started := time.Now()
	result0, err = s.AttachmentService.UploadBatch(ctx, userID, files, defaultType, groupID, expenseID, settlementID, isPublic)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.upload_batch"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) CreatePresignedUploadBatch(ctx context.Context, userID int64, req dto.BatchPresignedUploadRequest) (result0 *dto.BatchPresignedUploadResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AttachmentService.CreatePresignedUploadBatch(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.create_presigned_upload_batch"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) ConfirmPresignedUploadBatch(ctx context.Context, userID int64, req dto.BatchConfirmUploadRequest) (result0 *dto.BatchUploadResponse, err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	fields = append(fields, operationFields(req)...)
	started := time.Now()
	result0, err = s.AttachmentService.ConfirmPresignedUploadBatch(ctx, userID, req)
	if err == nil {
		fields = append(fields, operationFields(result0)...)
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.confirm_presigned_upload_batch"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) DownloadZipStream(ctx context.Context, userID int64, ids []int64, w io.Writer) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID)}
	started := time.Now()
	err = s.AttachmentService.DownloadZipStream(ctx, userID, ids, w)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.download_zip_stream"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}

func (s *attachmentLogging) DeleteBatch(ctx context.Context, userID int64, ids []int64, hardDelete bool) (err error) {
	fields := []domainlogger.Field{domainlogger.Any("user_id", userID), domainlogger.Bool("hard_delete", hardDelete)}
	started := time.Now()
	err = s.AttachmentService.DeleteBatch(ctx, userID, ids, hardDelete)
	if err == nil {
		s.log.Info(ctx, "operation completed", append(fields, domainlogger.String("event", "attachment.delete_batch"), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds()))...)
	}
	return
}
