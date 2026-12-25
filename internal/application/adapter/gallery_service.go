package adapter

import (
	"context"
	"io"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
)

type GalleryService interface {
	ListAlbums(context.Context, int64, int64, dto.GalleryListRequest) (*dto.GalleryAlbumsResponse, error)
	CreateAlbum(context.Context, int64, int64, dto.CreateGalleryAlbumRequest) (*dto.GalleryAlbumResponse, error)
	GetAlbum(context.Context, int64, int64, int64) (*dto.GalleryAlbumResponse, error)
	UpdateAlbum(context.Context, int64, int64, int64, dto.UpdateGalleryAlbumRequest) (*dto.GalleryAlbumResponse, error)
	DeleteAlbum(context.Context, int64, int64, int64) error
	ListMedia(context.Context, int64, int64, int64, dto.GalleryListRequest) (*dto.GalleryMediaListResponse, error)
	AddMedia(context.Context, int64, int64, int64, dto.AddGalleryMediaRequest) (*dto.GalleryMediaListResponse, error)
	GetMedia(context.Context, int64, int64, int64, int64) (*dto.GalleryMediaResponse, error)
	UpdateMedia(context.Context, int64, int64, int64, int64, dto.UpdateGalleryMediaRequest) (*dto.GalleryMediaResponse, error)
	DeleteMedia(context.Context, int64, int64, int64, int64) error
}

type GalleryAttachmentPolicy interface {
	Read(context.Context, *entity.Attachment, int64) error
	Delete(context.Context, *entity.Attachment, int64) error
}

type GalleryMediaInfo struct {
	Width       int
	Height      int
	DurationMS  *int64
	PreviewJPEG []byte
}

type GalleryMediaInspector interface {
	Inspect(context.Context, io.Reader, string, int64) (GalleryMediaInfo, error)
}
