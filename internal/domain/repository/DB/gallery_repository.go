package DB

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/entity"
)

type GalleryFilter struct {
	Search string
	Kind   string
	Sort   string
	Limit  int
	Offset int
}

type GalleryCounts struct {
	AlbumID    int64
	ImageCount int64
	VideoCount int64
}

type GalleryNavigation struct {
	Position        int64
	Total           int64
	PreviousMediaID *int64
	NextMediaID     *int64
}

type GalleryRepository interface {
	FindGroup(context.Context, int64, bool) (*entity.Group, error)
	FindActiveMember(context.Context, int64, int64, bool) (*entity.GroupMember, error)
	FindAlbum(context.Context, int64, int64, bool) (*entity.GalleryAlbum, error)
	ListAlbums(context.Context, int64, GalleryFilter) ([]entity.GalleryAlbum, int64, error)
	Counts(context.Context, int64) ([]GalleryCounts, error)
	Covers(context.Context, []int64) (map[int64]*entity.GalleryMedia, error)
	CreateAlbum(context.Context, *entity.GalleryAlbum) error
	UpdateAlbum(context.Context, *entity.GalleryAlbum) error
	DeleteAlbum(context.Context, *entity.GalleryAlbum) error
	FindMedia(context.Context, int64, int64, bool) (*entity.GalleryMedia, error)
	FindMediaByAttachment(context.Context, int64) (*entity.GalleryMedia, error)
	ListMedia(context.Context, int64, GalleryFilter) ([]entity.GalleryMedia, int64, error)
	Navigation(context.Context, int64, int64) (GalleryNavigation, error)
	FindAttachmentsForUpdate(context.Context, []int64) ([]*entity.Attachment, error)
	CreatePreview(context.Context, *entity.Attachment) error
	UpdateDimensions(context.Context, *entity.Attachment) error
	CreateMedia(context.Context, *entity.GalleryMedia) error
	UpdateMedia(context.Context, *entity.GalleryMedia) error
	DeleteMedia(context.Context, *entity.GalleryMedia) error
	EnqueueDeletions(context.Context, []string) error
	PendingDeletions(context.Context, int) ([]string, error)
	CompleteDeletions(context.Context, []string) error
}
