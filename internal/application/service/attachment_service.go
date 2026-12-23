package service

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
	domain_storage "github.com/Doratou/Backend/internal/domain/repository/storage"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/google/uuid"
)

type AttachmentServiceConfig struct {
	PublicURLPrefix     string
	DefaultPresignedTTL time.Duration
	GalleryPolicy       adapter.GalleryAttachmentPolicy
}

type attachmentService struct {
	attachmentRepo domain_db.AttachmentRepository
	groupRepo      domain_db.GroupRepository
	storageRepo    domain_storage.StorageRepository
	cfg            AttachmentServiceConfig
	consts         *bootstrap.Constant
	expenseRepo    domain_db.ExpenseRepository
	settlementRepo domain_db.SettlementRepository
	userRepo       domain_db.UserRepository
	dbTrx          database.TrxManager
	uploads        domain_db.GroupUploadRepository
}

func NewAttachmentService(
	attachmentRepo domain_db.AttachmentRepository,
	groupRepo domain_db.GroupRepository,
	expenseRepo domain_db.ExpenseRepository,
	settlementRepo domain_db.SettlementRepository,
	userRepo domain_db.UserRepository,
	dbTrx database.TrxManager,
	storageRepo domain_storage.StorageRepository,
	cfg AttachmentServiceConfig,
	consts *bootstrap.Constant,
	uploads domain_db.GroupUploadRepository,
) adapter.AttachmentService {
	if cfg.DefaultPresignedTTL <= 0 {
		defaultTTL := consts.Attachment.DefaultPresignedTTL
		log.Printf("[CONFIG NOTICE] DefaultPresignedTTL not configured or non-positive (%v), applying default: %v", cfg.DefaultPresignedTTL, defaultTTL)
		cfg.DefaultPresignedTTL = defaultTTL
	}

	return &attachmentService{
		attachmentRepo: attachmentRepo,
		groupRepo:      groupRepo,
		storageRepo:    storageRepo,
		cfg:            cfg,
		consts:         consts,
		uploads:        uploads,
		expenseRepo:    expenseRepo, settlementRepo: settlementRepo, userRepo: userRepo, dbTrx: dbTrx,
	}
}

// Upload handles receiving a multipart file, validating, uploading to storage, and storing in DB.
func (s *attachmentService) Upload(ctx context.Context, userID int64, fileHeader *multipart.FileHeader, req dto.UploadAttachmentRequest) (*dto.AttachmentResponse, error) {
	if err := s.validateReceiptUpload(ctx, userID, req.Type, req.ExpenseID, req.SettlementID); err != nil {
		return nil, err
	}
	if fileHeader == nil {
		return nil, exception.Wrap(exception.ErrBadRequest, fmt.Errorf("file is required"))
	}

	file, err := fileHeader.Open()
	if err != nil {
		return nil, exception.Wrap(exception.ErrBadRequest, fmt.Errorf("unable to read file: %w", err))
	}
	defer file.Close()

	// 1. Detect actual MIME type from magic bytes
	headerBytes := make([]byte, 512)
	n, err := file.Read(headerBytes)
	if err != nil && err != io.EOF {
		return nil, exception.Wrap(exception.ErrBadRequest, fmt.Errorf("failed to read file header: %w", err))
	}
	detectedMime := http.DetectContentType(headerBytes[:n])

	// 2. Validate MIME type and file size against limits
	if err := s.validateFile(req.Type, fileHeader.Size, detectedMime); err != nil {
		return nil, err
	}

	// 2.1 Validate group context and membership
	if err := s.validateGroupContext(ctx, userID, req.GroupID, req.Type); err != nil {
		return nil, err
	}

	// 3. Compute SHA-256 hash of file content
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	fileHash := hex.EncodeToString(hasher.Sum(nil))

	// 4. Extract image dimensions if applicable
	var width, height *int
	if strings.HasPrefix(detectedMime, "image/") {
		if _, err := file.Seek(0, io.SeekStart); err == nil {
			if cfg, _, err := image.DecodeConfig(file); err == nil {
				w := cfg.Width
				h := cfg.Height
				width = &w
				height = &h
			}
		}
	}

	// 5. Reset seek for upload
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}

	// 6. Determine public status and generate safe object key
	isPublic := s.resolveIsPublic(req.Type, req.IsPublic)
	objectKey := s.generateObjectKey(userID, req.Type, fileHeader.Filename)

	// 7. Upload to RustFS / S3 storage
	if _, err := s.storageRepo.UploadFile(ctx, objectKey, file, fileHeader.Size, detectedMime); err != nil {
		return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
	}

	// 8. Persist metadata in Postgres database
	now := time.Now().UTC()
	attachment := &entity.Attachment{
		UploadedByUserID: &userID,
		GroupID:          req.GroupID,
		ExpenseID:        req.ExpenseID,
		Type:             req.Type,
		OriginalFilename: &fileHeader.Filename,
		ObjectKey:        &objectKey,
		MimeType:         &detectedMime,
		FileSizeBytes:    &fileHeader.Size,
		FileHash:         &fileHash,
		Width:            width,
		Height:           height,
		IsPublic:         isPublic,
		UploadedAt:       &now,
	}

	if err := s.attachmentRepo.Create(ctx, attachment); err != nil {
		// Rollback file in storage to prevent orphaned files
		_ = s.storageRepo.DeleteFile(context.Background(), objectKey)
		return nil, err
	}

	accessURL, _ := s.buildAccessURL(ctx, objectKey, isPublic)
	return dto.ToAttachmentResponse(attachment, accessURL), nil
}

// UploadBatch handles uploading multiple multipart files with partial-success tolerance.
func (s *attachmentService) UploadBatch(
	ctx context.Context,
	userID int64,
	files []*multipart.FileHeader,
	defaultType enum.AttachmentType,
	groupID, expenseID, settlementID *int64,
	isPublic *bool,
) (*dto.BatchUploadResponse, error) {
	if err := s.validateReceiptUpload(ctx, userID, defaultType, expenseID, settlementID); err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, exception.Wrap(exception.ErrBadRequest, fmt.Errorf("no files provided for batch upload"))
	}

	if err := s.validateGroupContext(ctx, userID, groupID, defaultType); err != nil {
		return nil, err
	}

	var (
		validEntities  []*entity.Attachment
		uploadedKeys   []string
		failures       []dto.BatchUploadItemFailure
		resolvedPublic = s.resolveIsPublic(defaultType, isPublic)
	)

	for _, fileHeader := range files {
		if fileHeader == nil {
			continue
		}

		file, err := fileHeader.Open()
		if err != nil {
			failures = append(failures, dto.BatchUploadItemFailure{
				Filename: fileHeader.Filename,
				Error:    fmt.Sprintf("cannot open file: %v", err),
			})
			continue
		}

		headerBytes := make([]byte, 512)
		n, err := file.Read(headerBytes)
		if err != nil && err != io.EOF {
			file.Close()
			failures = append(failures, dto.BatchUploadItemFailure{
				Filename: fileHeader.Filename,
				Error:    fmt.Sprintf("failed to read file header: %v", err),
			})
			continue
		}
		detectedMime := http.DetectContentType(headerBytes[:n])

		if err := s.validateFile(defaultType, fileHeader.Size, detectedMime); err != nil {
			file.Close()
			failures = append(failures, dto.BatchUploadItemFailure{
				Filename: fileHeader.Filename,
				Error:    err.Error(),
			})
			continue
		}

		if _, err := file.Seek(0, io.SeekStart); err != nil {
			file.Close()
			failures = append(failures, dto.BatchUploadItemFailure{
				Filename: fileHeader.Filename,
				Error:    fmt.Sprintf("seek error: %v", err),
			})
			continue
		}
		hasher := sha256.New()
		if _, err := io.Copy(hasher, file); err != nil {
			file.Close()
			failures = append(failures, dto.BatchUploadItemFailure{
				Filename: fileHeader.Filename,
				Error:    fmt.Sprintf("hash error: %v", err),
			})
			continue
		}
		fileHash := hex.EncodeToString(hasher.Sum(nil))

		var width, height *int
		if strings.HasPrefix(detectedMime, "image/") {
			if _, err := file.Seek(0, io.SeekStart); err == nil {
				if cfg, _, err := image.DecodeConfig(file); err == nil {
					w := cfg.Width
					h := cfg.Height
					width = &w
					height = &h
				}
			}
		}

		if _, err := file.Seek(0, io.SeekStart); err != nil {
			file.Close()
			failures = append(failures, dto.BatchUploadItemFailure{
				Filename: fileHeader.Filename,
				Error:    fmt.Sprintf("seek before upload error: %v", err),
			})
			continue
		}

		objectKey := s.generateObjectKey(userID, defaultType, fileHeader.Filename)

		if _, err := s.storageRepo.UploadFile(ctx, objectKey, file, fileHeader.Size, detectedMime); err != nil {
			file.Close()
			failures = append(failures, dto.BatchUploadItemFailure{
				Filename: fileHeader.Filename,
				Error:    fmt.Sprintf("storage upload error: %v", err),
			})
			continue
		}
		file.Close()
		uploadedKeys = append(uploadedKeys, objectKey)

		now := time.Now().UTC()
		validEntities = append(validEntities, &entity.Attachment{
			UploadedByUserID: &userID,
			GroupID:          groupID,
			ExpenseID:        expenseID,
			Type:             defaultType,
			OriginalFilename: &fileHeader.Filename,
			ObjectKey:        &objectKey,
			MimeType:         &detectedMime,
			FileSizeBytes:    &fileHeader.Size,
			FileHash:         &fileHash,
			Width:            width,
			Height:           height,
			IsPublic:         resolvedPublic,
			UploadedAt:       &now,
		})
	}

	if len(validEntities) > 0 {
		if err := s.attachmentRepo.CreateBatch(ctx, validEntities); err != nil {
			_ = s.storageRepo.DeleteFilesBatch(context.Background(), uploadedKeys)
			return nil, err
		}
	}

	items := make([]*dto.AttachmentResponse, len(validEntities))
	for i, ent := range validEntities {
		url, _ := s.buildAccessURL(ctx, *ent.ObjectKey, ent.IsPublic)
		items[i] = dto.ToAttachmentResponse(ent, url)
	}

	return &dto.BatchUploadResponse{
		SuccessCount: len(items),
		FailureCount: len(failures),
		Items:        items,
		Failures:     failures,
	}, nil
}

// CreatePresignedUpload generates a presigned PUT URL allowing clients to upload directly to RustFS.
func (s *attachmentService) CreatePresignedUpload(ctx context.Context, userID int64, req dto.PresignedUploadRequest) (*dto.PresignedUploadResponse, error) {
	if err := s.validateReceiptUpload(ctx, userID, req.Type, req.ExpenseID, req.SettlementID); err != nil {
		return nil, err
	}
	if err := s.validateFile(req.Type, req.FileSizeBytes, req.MimeType); err != nil {
		return nil, err
	}

	if err := s.validateGroupContext(ctx, userID, req.GroupID, req.Type); err != nil {
		return nil, err
	}

	objectKey := s.generateObjectKey(userID, req.Type, req.Filename)
	uploadURL, err := s.storageRepo.GetPresignedUploadURL(ctx, objectKey, req.FileSizeBytes, s.cfg.DefaultPresignedTTL)
	if err != nil {
		return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
	}
	err = s.uploads.ReserveUploads(ctx, []entity.GroupUploadReservation{{
		ObjectKey: objectKey, GroupID: req.GroupID, UserID: userID, Type: req.Type,
		SizeBytes: req.FileSizeBytes, ExpiresAt: time.Now().Add(s.cfg.DefaultPresignedTTL),
	}})
	if err != nil {
		return nil, err
	}

	return &dto.PresignedUploadResponse{
		UploadURL:        uploadURL,
		ObjectKey:        objectKey,
		ExpiresInSeconds: int64(s.cfg.DefaultPresignedTTL.Seconds()),
	}, nil
}

// CreatePresignedUploadBatch generates direct upload PUT URLs for multiple items.
func (s *attachmentService) CreatePresignedUploadBatch(ctx context.Context, userID int64, req dto.BatchPresignedUploadRequest) (*dto.BatchPresignedUploadResponse, error) {
	items := make([]dto.BatchPresignedUploadItemResponse, 0, len(req.Items))
	reservations := make([]entity.GroupUploadReservation, 0, len(req.Items))

	for _, item := range req.Items {
		if err := s.validateReceiptUpload(ctx, userID, item.Type, item.ExpenseID, item.SettlementID); err != nil {
			return nil, err
		}
		if err := s.validateFile(item.Type, item.FileSizeBytes, item.MimeType); err != nil {
			return nil, err
		}

		if err := s.validateGroupContext(ctx, userID, item.GroupID, item.Type); err != nil {
			return nil, err
		}

		objectKey := s.generateObjectKey(userID, item.Type, item.Filename)
		uploadURL, err := s.storageRepo.GetPresignedUploadURL(ctx, objectKey, item.FileSizeBytes, s.cfg.DefaultPresignedTTL)
		if err != nil {
			return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
		}
		reservations = append(reservations, entity.GroupUploadReservation{
			ObjectKey: objectKey, GroupID: item.GroupID, UserID: userID, Type: item.Type,
			SizeBytes: item.FileSizeBytes, ExpiresAt: time.Now().Add(s.cfg.DefaultPresignedTTL),
		})

		items = append(items, dto.BatchPresignedUploadItemResponse{
			Filename:         item.Filename,
			UploadURL:        uploadURL,
			ObjectKey:        objectKey,
			ExpiresInSeconds: int64(s.cfg.DefaultPresignedTTL.Seconds()),
		})
	}
	if err := s.uploads.ReserveUploads(ctx, reservations); err != nil {
		return nil, err
	}

	return &dto.BatchPresignedUploadResponse{
		Items: items,
	}, nil
}

// ConfirmPresignedUpload registers the metadata in Postgres after client completes direct upload to RustFS.
func (s *attachmentService) ConfirmPresignedUpload(ctx context.Context, userID int64, req dto.ConfirmPresignedUploadRequest) (*dto.AttachmentResponse, error) {
	if err := s.validateReceiptUpload(ctx, userID, req.Type, req.ExpenseID, req.SettlementID); err != nil {
		return nil, err
	}
	if err := s.validateReceiptObjectKey(ctx, userID, req.Type, req.ObjectKey); err != nil {
		return nil, err
	}
	if err := s.validateGroupContext(ctx, userID, req.GroupID, req.Type); err != nil {
		return nil, err
	}

	if err := s.uploads.ValidateUpload(ctx, req.ObjectKey, req.GroupID, userID, req.Type, 0); err != nil {
		return nil, err
	}

	stat, err := s.storageRepo.StatObject(ctx, req.ObjectKey)
	if err != nil {
		return nil, exception.Wrap(exception.ErrAttachmentNotFound, fmt.Errorf("uploaded file not found in storage: %w", err))
	}

	if err := s.uploads.ValidateUpload(ctx, req.ObjectKey, req.GroupID, userID, req.Type, stat.Size); err != nil {
		return nil, err
	}

	stored, err := s.snapshotPresignedFile(ctx, req.ObjectKey, req.Type, stat)
	if err != nil {
		return nil, err
	}
	isPublic := s.resolveIsPublic(req.Type, req.IsPublic)
	now := time.Now().UTC()
	attachment := &entity.Attachment{
		UploadedByUserID: &userID,
		GroupID:          req.GroupID,
		ExpenseID:        req.ExpenseID,
		Type:             req.Type,
		OriginalFilename: &req.OriginalFilename,
		ObjectKey:        &stored.Key,
		MimeType:         &stored.ContentType,
		FileSizeBytes:    &stored.Size,
		FileHash:         &stored.ETag,
		IsPublic:         isPublic,
		UploadedAt:       &now,
	}

	err = s.dbTrx.WithTransaction(ctx, func(tx context.Context) error {
		if err := s.uploads.ConsumeUpload(tx, req.ObjectKey, req.GroupID, userID, req.Type, stored.Size); err != nil {
			return err
		}
		return s.attachmentRepo.Create(tx, attachment)
	})
	if err != nil {
		_ = s.storageRepo.DeleteFile(ctx, stored.Key)
		return nil, err
	}

	_ = s.storageRepo.DeleteFile(ctx, req.ObjectKey)
	accessURL, _ := s.buildAccessURL(ctx, stored.Key, isPublic)
	return dto.ToAttachmentResponse(attachment, accessURL), nil
}

// ConfirmPresignedUploadBatch confirms and creates database records for multiple uploaded items.
func (s *attachmentService) ConfirmPresignedUploadBatch(ctx context.Context, userID int64, req dto.BatchConfirmUploadRequest) (*dto.BatchUploadResponse, error) {
	items := make([]*dto.AttachmentResponse, 0, len(req.Items))
	var failures []dto.BatchUploadItemFailure
	for _, item := range req.Items {
		attachment, err := s.ConfirmPresignedUpload(ctx, userID, dto.ConfirmPresignedUploadRequest(item))
		if err != nil {
			failures = append(failures, dto.BatchUploadItemFailure{Filename: item.OriginalFilename, Error: err.Error()})
			continue
		}
		items = append(items, attachment)
	}
	return &dto.BatchUploadResponse{
		SuccessCount: len(items), FailureCount: len(failures), Items: items, Failures: failures,
	}, nil
}

func (s *attachmentService) CleanupExpiredUploads(ctx context.Context) error {
	keys, err := s.uploads.ExpiredUploads(ctx, 100)
	if err != nil || len(keys) == 0 {
		return err
	}
	if err := s.storageRepo.DeleteFilesBatch(ctx, keys); err != nil {
		return err
	}
	return s.uploads.DeleteExpiredUploads(ctx, keys)
}

// GetByID retrieves attachment metadata and generates an access URL, checking permissions for private files.
func (s *attachmentService) GetByID(ctx context.Context, id int64, requestingUserID *int64) (*dto.AttachmentResponse, error) {
	attachment, err := s.attachmentRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.validateAttachmentAccess(ctx, attachment, requestingUserID); err != nil {
		return nil, err
	}

	accessURL, _ := s.buildAccessURL(ctx, *attachment.ObjectKey, attachment.IsPublic)
	return dto.ToAttachmentResponse(attachment, accessURL), nil
}

// GetByIDWithRelations retrieves attachment metadata with associated User, Group, and Expense preloaded.
func (s *attachmentService) GetByIDWithRelations(ctx context.Context, id int64, requestingUserID *int64) (*dto.AttachmentResponse, error) {
	attachment, err := s.attachmentRepo.FindByIDWithRelations(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.validateAttachmentAccess(ctx, attachment, requestingUserID); err != nil {
		return nil, err
	}

	accessURL, _ := s.buildAccessURL(ctx, *attachment.ObjectKey, attachment.IsPublic)
	return dto.ToAttachmentResponse(attachment, accessURL), nil
}

// GetByObjectKey retrieves attachment metadata by object storage key.
func (s *attachmentService) GetByObjectKey(ctx context.Context, objectKey string) (*dto.AttachmentResponse, error) {
	attachment, err := s.attachmentRepo.FindByObjectKey(ctx, objectKey)
	if err != nil {
		return nil, err
	}

	accessURL, _ := s.buildAccessURL(ctx, *attachment.ObjectKey, attachment.IsPublic)
	return dto.ToAttachmentResponse(attachment, accessURL), nil
}

// List retrieves paginated attachments matching filter criteria.
func (s *attachmentService) List(ctx context.Context, filter dto.AttachmentFilterRequest) (*dto.AttachmentListResponse, error) {
	return s.listForUser(ctx, filter, nil)
}

func (s *attachmentService) listForUser(ctx context.Context, filter dto.AttachmentFilterRequest, userID *int64) (*dto.AttachmentListResponse, error) {
	repoFilter := domain_db.AttachmentFilter{
		ReceiptViewerUserID: userID,
		UploadedByUserID:    filter.UploadedByUserID,
		GroupID:             filter.GroupID,
		ExpenseID:           filter.ExpenseID,
		Type:                filter.Type,
		IsPublic:            filter.IsPublic,
		Search:              filter.Search,
		PreloadRelations:    filter.IncludeRelations,
	}

	repoPagination := domain_db.Pagination{
		Page:     filter.Page,
		PageSize: filter.PageSize,
	}

	items, total, err := s.attachmentRepo.List(ctx, repoFilter, repoPagination)
	if err != nil {
		return nil, err
	}

	responses := make([]*dto.AttachmentResponse, len(items))
	for i, item := range items {
		accessURL, _ := s.buildAccessURL(ctx, *item.ObjectKey, item.IsPublic && !isReceipt(item.Type))
		responses[i] = dto.ToAttachmentResponse(item, accessURL)
	}

	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}

	totalPages := int((total + int64(pageSize) - 1) / int64(pageSize))

	return &dto.AttachmentListResponse{
		Items:      responses,
		TotalCount: total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// GetByGroup retrieves attachments associated with a specific group, ensuring caller is an active member.
func (s *attachmentService) GetByGroup(ctx context.Context, groupID int64, requestingUserID int64, attType *enum.AttachmentType, page, pageSize int) (*dto.AttachmentListResponse, error) {
	isMember, err := s.groupRepo.IsActiveMember(ctx, groupID, requestingUserID)
	if err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	if !isMember {
		return nil, exception.ErrGroupForbidden
	}

	filter := dto.AttachmentFilterRequest{
		GroupID:          &groupID,
		Type:             attType,
		IncludeRelations: true,
		Page:             page,
		PageSize:         pageSize,
	}
	return s.listForUser(ctx, filter, &requestingUserID)
}

// GetByExpense retrieves attachments tied to a specific expense, enforcing access permissions.
func (s *attachmentService) GetByExpense(ctx context.Context, expenseID int64, requestingUserID int64) ([]*dto.AttachmentResponse, error) {
	if err := s.validateExpenseReceiptAccess(ctx, &entity.Attachment{ExpenseID: &expenseID}, requestingUserID, false); err != nil {
		return nil, err
	}
	attachments, err := s.attachmentRepo.FindByExpense(ctx, expenseID)
	if err != nil {
		return nil, err
	}

	for _, att := range attachments {
		if err := s.validateAttachmentAccess(ctx, att, &requestingUserID); err != nil {
			return nil, err
		}
	}

	responses := make([]*dto.AttachmentResponse, len(attachments))
	for i, att := range attachments {
		accessURL, _ := s.buildAccessURL(ctx, *att.ObjectKey, att.IsPublic)
		responses[i] = dto.ToAttachmentResponse(att, accessURL)
	}
	return responses, nil
}

// GetBatchURLs generates active access URLs for multiple attachment IDs.
func (s *attachmentService) GetBatchURLs(ctx context.Context, userID int64, ids []int64, expiry time.Duration) (*dto.BatchURLsResponse, error) {
	attachments, err := s.attachmentRepo.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	urls, err := s.resolveAccessURLs(ctx, userID, ids, expiry)
	if err != nil {
		return nil, err
	}
	items := make([]dto.BatchURLItem, 0, len(attachments))
	for _, attachment := range attachments {
		if attachment.ObjectKey == nil {
			continue
		}
		url := urls[attachment.ID]
		if url == "" {
			return nil, exception.ErrAttachmentForbidden
		}
		items = append(items, dto.BatchURLItem{ID: attachment.ID, AccessURL: url})
	}
	return &dto.BatchURLsResponse{Items: items}, nil
}

// DownloadZipStream streams an on-the-fly zip archive containing the requested attachments.
func (s *attachmentService) DownloadZipStream(ctx context.Context, userID int64, ids []int64, w io.Writer) error {
	if len(ids) == 0 {
		return exception.Wrap(exception.ErrBadRequest, fmt.Errorf("no ids provided for zip download"))
	}

	attachments, err := s.attachmentRepo.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	if len(attachments) == 0 {
		return exception.ErrAttachmentNotFound
	}
	for _, attachment := range attachments {
		if err := s.validateAttachmentAccess(ctx, attachment, &userID); err != nil {
			return err
		}
	}

	zipWriter := zip.NewWriter(w)
	defer zipWriter.Close()

	usedNames := make(map[string]int)

	for _, att := range attachments {
		if att.ObjectKey == nil {
			continue
		}

		rc, err := s.storageRepo.DownloadFile(ctx, *att.ObjectKey)
		if err != nil {
			log.Printf("[ZIP DOWNLOAD WARNING] skipping object %q: %v", *att.ObjectKey, err)
			continue
		}

		baseName := "file"
		if att.OriginalFilename != nil && *att.OriginalFilename != "" {
			baseName = *att.OriginalFilename
		}

		cleanName := baseName
		count := usedNames[baseName]
		if count > 0 {
			ext := filepath.Ext(baseName)
			raw := strings.TrimSuffix(baseName, ext)
			cleanName = fmt.Sprintf("%s_%d%s", raw, count, ext)
		}
		usedNames[baseName]++

		entryHeader := &zip.FileHeader{
			Name:     cleanName,
			Method:   zip.Deflate,
			Modified: time.Now().UTC(),
		}
		if att.FileSizeBytes != nil {
			entryHeader.UncompressedSize64 = uint64(*att.FileSizeBytes)
		}

		entryWriter, err := zipWriter.CreateHeader(entryHeader)
		if err != nil {
			rc.Close()
			return exception.Wrap(exception.ErrInternal, err)
		}

		if _, err := io.Copy(entryWriter, rc); err != nil {
			rc.Close()
			return exception.Wrap(exception.ErrInternal, err)
		}
		rc.Close()
	}

	return zipWriter.Flush()
}

// Delete removes the attachment metadata, optionally hard-deleting the underlying storage object.
// Enforces dual-ownership: permitted for uploader OR group owner (moderation).
func (s *attachmentService) Delete(ctx context.Context, userID int64, id int64, hardDelete bool) error {
	attachment, err := s.attachmentRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	remove := func(tx context.Context) error { return s.deleteAttachment(tx, userID, id, hardDelete) }
	if isReceipt(attachment.Type) || attachment.GroupID != nil {
		err = s.dbTrx.WithTransaction(ctx, remove)
	} else {
		err = remove(ctx)
	}
	if err == nil && hardDelete {
		s.removeStoredAttachments(ctx, []*entity.Attachment{attachment})
	}
	return err
}

func (s *attachmentService) deleteAttachment(ctx context.Context, userID, id int64, hardDelete bool) error {
	attachment, err := s.attachmentRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.validateDeletePermission(ctx, attachment, userID); err != nil {
		return err
	}
	if err := s.lockExpenseReceipt(ctx, attachment); err != nil {
		return err
	}

	if hardDelete {
		return s.attachmentRepo.HardDeleteByID(ctx, id)
	}

	return s.attachmentRepo.DeleteByID(ctx, id)
}

// DeleteBatch deletes multiple attachments (soft or hard, with group owner moderation support).
func (s *attachmentService) DeleteBatch(ctx context.Context, userID int64, ids []int64, hardDelete bool) error {
	attachments, err := s.attachmentRepo.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	err = s.dbTrx.WithTransaction(ctx, func(tx context.Context) error { return s.deleteAttachmentBatch(tx, userID, ids, hardDelete) })
	if err == nil && hardDelete {
		s.removeStoredAttachments(ctx, attachments)
	}
	return err
}

func (s *attachmentService) deleteAttachmentBatch(ctx context.Context, userID int64, ids []int64, hardDelete bool) error {
	if len(ids) == 0 {
		return nil
	}

	attachments, err := s.attachmentRepo.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	if len(attachments) == 0 {
		return exception.ErrAttachmentNotFound
	}

	sort.Slice(attachments, func(i, j int) bool {
		var leftGroup, rightGroup int64
		if attachments[i].GroupID != nil {
			leftGroup = *attachments[i].GroupID
		}
		if attachments[j].GroupID != nil {
			rightGroup = *attachments[j].GroupID
		}
		if leftGroup != rightGroup {
			return leftGroup < rightGroup
		}
		var left, right int64
		if attachments[i].ExpenseID != nil {
			left = *attachments[i].ExpenseID
		}
		if attachments[j].ExpenseID != nil {
			right = *attachments[j].ExpenseID
		}
		if left != right {
			return left < right
		}
		return attachments[i].ID < attachments[j].ID
	})
	for _, att := range attachments {
		if err := s.validateDeletePermission(ctx, att, userID); err != nil {
			return err
		}
		if err := s.lockExpenseReceipt(ctx, att); err != nil {
			return err
		}
	}
	if hardDelete {
		return s.attachmentRepo.HardDeleteByIDs(ctx, ids)
	}

	return s.attachmentRepo.DeleteByIDs(ctx, ids)
}

func (s *attachmentService) removeStoredAttachments(ctx context.Context, attachments []*entity.Attachment) {
	var keys []string
	for _, attachment := range attachments {
		if attachment.ObjectKey != nil {
			keys = append(keys, *attachment.ObjectKey)
		}
		if attachment.ThumbnailObjectKey != nil {
			keys = append(keys, *attachment.ThumbnailObjectKey)
		}
	}
	if len(keys) > 0 {
		_ = s.storageRepo.DeleteFilesBatch(ctx, keys)
	}
}

// DownloadStream streams the object from storage for direct HTTP proxy download, checking access rights for private files.
func (s *attachmentService) DownloadStream(ctx context.Context, id int64, requestingUserID *int64, role enum.UserRole) (io.ReadCloser, *dto.FileStreamMeta, error) {
	attachment, err := s.attachmentRepo.FindByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}

	if err := s.validateDownloadAccess(ctx, attachment, requestingUserID, role); err != nil {
		return nil, nil, err
	}

	rc, err := s.storageRepo.DownloadFile(ctx, *attachment.ObjectKey)
	if err != nil {
		return nil, nil, exception.Wrap(exception.ErrStorageUnavailable, err)
	}

	filename := "file"
	if attachment.OriginalFilename != nil && *attachment.OriginalFilename != "" {
		filename = *attachment.OriginalFilename
	}

	contentType := "application/octet-stream"
	if attachment.MimeType != nil && *attachment.MimeType != "" {
		contentType = *attachment.MimeType
	}

	var size int64
	if attachment.FileSizeBytes != nil {
		size = *attachment.FileSizeBytes
	}

	meta := &dto.FileStreamMeta{
		Filename:    filename,
		ContentType: contentType,
		Size:        size,
	}

	return rc, meta, nil
}

func (s *attachmentService) validateDownloadAccess(ctx context.Context, attachment *entity.Attachment, userID *int64, role enum.UserRole) error {
	if userID != nil && role == enum.UserRoleAdmin && (attachment.Type == enum.AttachmentTypeGroupCover ||
		isReceipt(attachment.Type) || isGalleryAttachment(attachment.Type)) {
		allowed, err := s.attachmentRepo.CanAdminDownloadGroupAttachment(ctx, *userID, attachment.ID)
		if err != nil || allowed {
			return err
		}
	}
	return s.validateAttachmentAccess(ctx, attachment, userID)
}

// --- Internal Helper Functions ---

func (s *attachmentService) validateFile(attType enum.AttachmentType, size int64, mimeType string) error {
	var maxAllowed int64
	switch attType {
	case enum.AttachmentTypeProfileImage:
		maxAllowed = s.consts.Attachment.MaxProfileImageSize
		if !strings.HasPrefix(mimeType, "image/") {
			return exception.ErrInvalidFileType
		}
	case enum.AttachmentTypeGroupCover:
		maxAllowed = s.consts.Attachment.MaxGroupCoverSize
		if !strings.HasPrefix(mimeType, "image/") {
			return exception.ErrInvalidFileType
		}
	case enum.AttachmentTypeGalleryImage:
		maxAllowed = s.consts.Attachment.MaxGalleryImageSize
		if mimeType != "image/jpeg" && mimeType != "image/png" && mimeType != "image/webp" {
			return exception.ErrInvalidFileType
		}
	case enum.AttachmentTypeGalleryVideo:
		maxAllowed = s.consts.Attachment.MaxGalleryVideoSize
		if mimeType != "video/mp4" {
			return exception.ErrInvalidFileType
		}
	case enum.AttachmentTypeExpenseReceipt, enum.AttachmentTypeSettlementReceipt:
		maxAllowed = s.consts.Attachment.MaxReceiptSize
		if !strings.HasPrefix(mimeType, "image/") && mimeType != "application/pdf" {
			return exception.ErrInvalidFileType
		}
	default:
		return exception.ErrInvalidFileType
	}

	if size <= 0 {
		return exception.ErrBadRequest
	}
	if maxAllowed > 0 && size > maxAllowed {
		return exception.ErrFileTooLarge
	}

	return nil
}

func (s *attachmentService) resolveIsPublic(attType enum.AttachmentType, isPublicReq *bool) bool {
	if isReceipt(attType) || isGalleryAttachment(attType) {
		return false
	}
	if isPublicReq != nil {
		return *isPublicReq
	}
	// Profile images and group covers are public by default
	if attType == enum.AttachmentTypeProfileImage || attType == enum.AttachmentTypeGroupCover {
		return true
	}
	return false
}

func (s *attachmentService) generateObjectKey(userID int64, attType enum.AttachmentType, filename string) string {
	now := time.Now().UTC()
	cleanExt := strings.ToLower(filepath.Ext(filename))
	cleanBase := strings.TrimSuffix(filepath.Base(filename), cleanExt)
	cleanBase = strings.ReplaceAll(cleanBase, " ", "_")
	if len(cleanBase) > 30 {
		cleanBase = cleanBase[:30]
	}
	uniqueID := uuid.New().String()

	directory := strings.ToLower(string(attType))
	if isReceipt(attType) {
		directory = fmt.Sprintf("%s/%d", directory, userID)
	}
	return fmt.Sprintf("attachments/%s/%04d/%02d/%s_%s%s",
		directory,
		now.Year(),
		now.Month(),
		uniqueID,
		cleanBase,
		cleanExt,
	)
}

func (s *attachmentService) buildAccessURL(ctx context.Context, objectKey string, isPublic bool) (string, error) {
	if isPublic && s.cfg.PublicURLPrefix != "" {
		path := &url.URL{Path: "/" + objectKey}
		return strings.TrimRight(s.cfg.PublicURLPrefix, "/") + path.EscapedPath(), nil
	}
	return s.storageRepo.GetPresignedURL(ctx, objectKey, s.cfg.DefaultPresignedTTL)
}

func (s *attachmentService) validateGroupContext(ctx context.Context, userID int64, groupID *int64, attType enum.AttachmentType) error {
	if isGalleryAttachment(attType) && groupID != nil && *groupID <= 0 {
		return exception.ErrBadRequest
	}
	if groupID == nil {
		if isGalleryAttachment(attType) {
			return exception.ErrBadRequest
		}
		return nil
	}

	group, _, err := s.groupRepo.FindByID(ctx, *groupID)
	if err != nil {
		return err
	}
	if !group.IsActiveAt(time.Now()) && !(attType == enum.AttachmentTypeSettlementReceipt &&
		group.Status == enum.GroupStatusSettling && !groupTransitionDue(group, time.Now())) {
		return exception.ErrGroupInvalidStatus
	}

	if attType == enum.AttachmentTypeGroupCover && groupadmin.Allows(ctx, userID, *groupID, groupadmin.Cover) {
		return nil
	}
	isMember, err := s.groupRepo.IsActiveMember(ctx, *groupID, userID)
	if err != nil {
		return exception.Wrap(exception.ErrInternal, err)
	}
	if !isMember {
		return exception.ErrGroupForbidden
	}

	if attType == enum.AttachmentTypeGroupCover && group.CreatedByUserID != userID {
		return exception.ErrGroupForbidden
	}

	return nil
}

func (s *attachmentService) validateAttachmentAccess(ctx context.Context, att *entity.Attachment, callerUserID *int64) error {
	if isGalleryAttachment(att.Type) {
		att.IsPublic = false
		if callerUserID == nil || s.cfg.GalleryPolicy == nil {
			return exception.ErrGalleryForbidden
		}
		return s.cfg.GalleryPolicy.Read(ctx, att, *callerUserID)
	}
	if att.Type == enum.AttachmentTypeSettlementReceipt {
		att.IsPublic = false
		if callerUserID == nil {
			return exception.ErrAttachmentForbidden
		}
		return s.validateSettlementReceiptAccess(ctx, att, *callerUserID, false)
	}
	if att.Type == enum.AttachmentTypeExpenseReceipt {
		att.IsPublic = false
		if callerUserID == nil {
			return exception.ErrAttachmentForbidden
		}
		return s.validateExpenseReceiptAccess(ctx, att, *callerUserID, false)
	}
	if att.IsPublic {
		return nil
	}

	if callerUserID == nil {
		return exception.ErrAttachmentForbidden
	}

	if att.UploadedByUserID != nil && *att.UploadedByUserID == *callerUserID {
		return nil
	}

	if att.GroupID != nil {
		isMember, err := s.groupRepo.IsActiveMember(ctx, *att.GroupID, *callerUserID)
		if err == nil && isMember {
			return nil
		}
	}

	return exception.ErrAttachmentForbidden
}

func (s *attachmentService) validateDeletePermission(ctx context.Context, att *entity.Attachment, userID int64) error {
	if att.GroupID != nil {
		group, err := s.settlementRepo.FindGroupByID(ctx, *att.GroupID, true)
		if err != nil {
			return err
		}
		if group.Status == enum.GroupStatusClosed {
			return exception.ErrGroupClosed
		}
		if !group.IsActiveAt(time.Now()) && !(att.Type == enum.AttachmentTypeSettlementReceipt &&
			group.Status == enum.GroupStatusSettling && !groupTransitionDue(group, time.Now())) {
			return exception.ErrGroupInactive
		}
	}
	if isGalleryAttachment(att.Type) {
		if s.cfg.GalleryPolicy == nil {
			return exception.ErrGalleryForbidden
		}
		if err := s.cfg.GalleryPolicy.Delete(ctx, att, userID); err != nil {
			return err
		}
	}
	if att.Type == enum.AttachmentTypeSettlementReceipt {
		return s.validateSettlementReceiptAccess(ctx, att, userID, true)
	}
	if att.Type == enum.AttachmentTypeExpenseReceipt {
		return s.validateExpenseReceiptAccess(ctx, att, userID, true)
	}
	if att.UploadedByUserID != nil && *att.UploadedByUserID == userID {
		return nil
	}

	if att.GroupID != nil {
		if group, _, err := s.groupRepo.FindByID(ctx, *att.GroupID); err == nil && group != nil {
			if group.CreatedByUserID == userID {
				return nil // Group owner has moderation rights to delete squad attachments
			}
		}
	}

	return exception.ErrAttachmentForbidden
}
