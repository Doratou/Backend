package entity

import "time"

type GalleryAlbum struct {
	BaseEntity
	GroupID           int64
	CreatedByMemberID int64
	CreatedByMember   *GroupMember `gorm:"foreignKey:CreatedByMemberID"`
	Title             string
	Description       string
	CoverMediaID      *int64
}

func (GalleryAlbum) TableName() string { return "gallery_albums" }

type GalleryMedia struct {
	BaseEntity
	GroupID             int64
	AlbumID             int64
	AttachmentID        int64
	Attachment          *Attachment `gorm:"foreignKey:AttachmentID"`
	PreviewAttachmentID *int64
	PreviewAttachment   *Attachment `gorm:"foreignKey:PreviewAttachmentID"`
	CreatedByMemberID   int64
	CreatedByMember     *GroupMember `gorm:"foreignKey:CreatedByMemberID"`
	Title               string
	Description         string
	Rotation            int
	DurationMS          *int64
}

func (GalleryMedia) TableName() string { return "gallery_media" }

// Object deletion is retried after committing metadata; a storage outage must
// not silently orphan files or undo a completed album deletion.
type GalleryFileDeletion struct {
	ObjectKey string `gorm:"primaryKey"`
	CreatedAt time.Time
}

func (GalleryFileDeletion) TableName() string { return "gallery_file_deletions" }
