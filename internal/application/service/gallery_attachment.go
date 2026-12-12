package service

import (
	"context"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	repo "github.com/Doratou/Backend/internal/domain/repository/DB"
)

func isGalleryAttachment(kind enum.AttachmentType) bool {
	return kind == enum.AttachmentTypeGalleryImage || kind == enum.AttachmentTypeGalleryVideo
}

type galleryAttachmentPolicy struct{ repo repo.GalleryRepository }

func NewGalleryAttachmentPolicy(r repo.GalleryRepository) adapter.GalleryAttachmentPolicy {
	return &galleryAttachmentPolicy{r}
}

func (p *galleryAttachmentPolicy) Read(ctx context.Context, a *entity.Attachment, userID int64) error {
	if a.GroupID == nil {
		return exception.ErrGalleryForbidden
	}
	if _, err := p.repo.FindGroup(ctx, *a.GroupID, false); err != nil {
		return err
	}
	m, err := p.repo.FindActiveMember(ctx, *a.GroupID, userID, false)
	if err != nil {
		return err
	}
	if m.User == nil || m.User.Status != enum.UserStatusActive {
		return exception.ErrUserInactive
	}
	item, err := p.repo.FindMediaByAttachment(ctx, a.ID)
	if err != nil {
		return err
	}
	if item == nil {
		if a.UploadedByUserID == nil || *a.UploadedByUserID != userID {
			return exception.ErrAttachmentForbidden
		}
		return nil
	}
	if item.DeletedAt.Valid {
		return exception.ErrGalleryMediaNotFound
	}
	_, err = p.repo.FindAlbum(ctx, *a.GroupID, item.AlbumID, false)
	return err
}

func (p *galleryAttachmentPolicy) Delete(ctx context.Context, a *entity.Attachment, userID int64) error {
	if err := p.Read(ctx, a, userID); err != nil {
		return err
	}
	// This lock also serializes publishing with a simultaneous generic deletion.
	items, err := p.repo.FindAttachmentsForUpdate(ctx, []int64{a.ID})
	if err != nil {
		return err
	}
	if len(items) != 1 {
		return exception.ErrAttachmentNotFound
	}
	bound, err := p.repo.FindMediaByAttachment(ctx, a.ID)
	if err != nil {
		return err
	}
	if bound != nil {
		return exception.ErrGalleryUseMediaEndpoint
	}
	return nil
}
