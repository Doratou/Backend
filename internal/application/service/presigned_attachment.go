package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/repository/storage"
	"github.com/google/uuid"
)

func (s *attachmentService) snapshotPresignedFile(ctx context.Context, key string, kind enum.AttachmentType, source *storage.ObjectStat) (*storage.ObjectStat, error) {
	if source.Size <= 0 {
		return nil, exception.ErrBadRequest
	}
	if !isReceipt(kind) {
		if err := s.validateFile(kind, source.Size, source.ContentType); err != nil {
			return nil, err
		}
	}
	file, err := s.storageRepo.DownloadFile(ctx, key)
	if err != nil {
		return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
	}
	defer file.Close()

	mime := source.ContentType
	var reader io.Reader = file
	if isReceipt(kind) || isGalleryAttachment(kind) {
		header := make([]byte, min(source.Size, 512))
		if _, err := io.ReadFull(file, header); err != nil {
			return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
		}
		mime = http.DetectContentType(header)
		if err := s.validateFile(kind, source.Size, mime); err != nil {
			return nil, err
		}
		reader = io.MultiReader(bytes.NewReader(header), file)
	}

	storedKey := "attachments/confirmed/" + strings.TrimPrefix(key, "attachments/") + "." + uuid.NewString()
	if _, err := s.storageRepo.UploadFile(ctx, storedKey, io.LimitReader(reader, source.Size), source.Size, mime); err != nil {
		_ = s.storageRepo.DeleteFile(ctx, storedKey)
		return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
	}
	stored, err := s.storageRepo.StatObject(ctx, storedKey)
	if err != nil || stored.Size != source.Size {
		_ = s.storageRepo.DeleteFile(ctx, storedKey)
		if err != nil {
			return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
		}
		return nil, exception.ErrBadRequest
	}
	stored.Key = storedKey
	return stored, nil
}
