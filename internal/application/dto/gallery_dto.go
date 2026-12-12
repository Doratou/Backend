package dto

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

type GalleryListRequest struct {
	Page   int                   `form:"page,default=1" binding:"min=1"`
	Limit  int                   `form:"limit,default=20" binding:"min=1,max=100"`
	Search string                `form:"search"`
	Kind   enum.GalleryMediaKind `form:"kind" binding:"omitempty,oneof=IMAGE VIDEO"`
	Sort   string                `form:"sort,default=newest" binding:"oneof=newest oldest"`
}

type GalleryMediaInput struct {
	AttachmentID        int64  `json:"attachment_id" binding:"required,gt=0"`
	PreviewAttachmentID *int64 `json:"preview_attachment_id" binding:"omitempty,gt=0"`
	Title               string `json:"title" binding:"required"`
	Description         string `json:"description"`
}

type CreateGalleryAlbumRequest struct {
	Title       string              `json:"title" binding:"required"`
	Description string              `json:"description"`
	Items       []GalleryMediaInput `json:"items" binding:"max=20,dive"`
}

type UpdateGalleryAlbumRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	// 0 resets the explicitly selected cover; absence preserves it.
	CoverMediaID *int64 `json:"cover_media_id" binding:"omitempty,min=0"`
}

type AddGalleryMediaRequest struct {
	Items []GalleryMediaInput `json:"items" binding:"required,min=1,max=20,dive"`
}

type UpdateGalleryMediaRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Rotation    *int    `json:"rotation" binding:"omitempty,oneof=0 90 180 270"`
}

type GalleryPersonResponse struct {
	MemberID       int64   `json:"member_id"`
	UserID         int64   `json:"user_id"`
	Name           string  `json:"name"`
	AvatarURL      *string `json:"avatar_url"`
	IsFormerMember bool    `json:"is_former_member"`
}

type GalleryMediaResponse struct {
	ID                  int64                      `json:"id"`
	AlbumID             int64                      `json:"album_id"`
	AttachmentID        int64                      `json:"attachment_id"`
	PreviewAttachmentID *int64                     `json:"preview_attachment_id"`
	Kind                enum.GalleryMediaKind      `json:"kind"`
	Title               string                     `json:"title"`
	Description         string                     `json:"description"`
	OriginalFilename    *string                    `json:"original_filename"`
	MimeType            *string                    `json:"mime_type"`
	FileSizeBytes       *int64                     `json:"file_size_bytes"`
	Width               *int                       `json:"width"`
	Height              *int                       `json:"height"`
	DurationMS          *int64                     `json:"duration_ms"`
	Rotation            int                        `json:"rotation"`
	AccessURL           string                     `json:"access_url"`
	PreviewURL          *string                    `json:"preview_url"`
	DownloadPath        string                     `json:"download_path"`
	URLExpiresInSeconds int64                      `json:"url_expires_in_seconds"`
	CreatedBy           *GalleryPersonResponse     `json:"created_by"`
	CanEdit             bool                       `json:"can_edit"`
	CanDelete           bool                       `json:"can_delete"`
	CreatedAt           time.Time                  `json:"created_at"`
	UpdatedAt           time.Time                  `json:"updated_at"`
	Navigation          *GalleryNavigationResponse `json:"navigation,omitempty"`
}

type GalleryNavigationResponse struct {
	Position        int64  `json:"position"`
	Total           int64  `json:"total"`
	PreviousMediaID *int64 `json:"previous_media_id"`
	NextMediaID     *int64 `json:"next_media_id"`
}

type GalleryAlbumResponse struct {
	ID                  int64                  `json:"id"`
	GroupID             int64                  `json:"group_id"`
	Title               string                 `json:"title"`
	Description         string                 `json:"description"`
	CreatedBy           *GalleryPersonResponse `json:"created_by"`
	MediaCount          int64                  `json:"media_count"`
	ImageCount          int64                  `json:"image_count"`
	VideoCount          int64                  `json:"video_count"`
	CoverMediaID        *int64                 `json:"cover_media_id"`
	CoverURL            *string                `json:"cover_url"`
	CoverKind           *enum.GalleryMediaKind `json:"cover_kind"`
	CoverRotation       int                    `json:"cover_rotation"`
	URLExpiresInSeconds int64                  `json:"url_expires_in_seconds"`
	CanAddMedia         bool                   `json:"can_add_media"`
	CanEdit             bool                   `json:"can_edit"`
	CanDelete           bool                   `json:"can_delete"`
	IsFrozen            bool                   `json:"is_frozen"`
	CreatedAt           time.Time              `json:"created_at"`
	UpdatedAt           time.Time              `json:"updated_at"`
}

type GalleryStorageResponse struct {
	LimitBytes     int64 `json:"limit_bytes"`
	UsedBytes      int64 `json:"used_bytes"`
	AvailableBytes int64 `json:"available_bytes"`
	MaxImageBytes  int64 `json:"max_image_bytes"`
	MaxVideoBytes  int64 `json:"max_video_bytes"`
}

type GallerySummaryResponse struct {
	AlbumCount int64 `json:"album_count"`
	ImageCount int64 `json:"image_count"`
	VideoCount int64 `json:"video_count"`
	MediaCount int64 `json:"media_count"`
}

type GalleryAlbumsResponse struct {
	GroupID        int64                     `json:"group_id"`
	ViewerMemberID int64                     `json:"viewer_member_id"`
	IsFrozen       bool                      `json:"is_frozen"`
	CanCreateAlbum bool                      `json:"can_create_album"`
	Summary        GallerySummaryResponse    `json:"summary"`
	Storage        GalleryStorageResponse    `json:"storage"`
	Items          []GalleryAlbumResponse    `json:"items"`
	Pagination     GalleryPaginationResponse `json:"pagination"`
}

type GalleryMediaListResponse struct {
	Album      GalleryAlbumResponse      `json:"album"`
	Items      []GalleryMediaResponse    `json:"items"`
	Pagination GalleryPaginationResponse `json:"pagination"`
}

type GalleryPaginationResponse struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}
