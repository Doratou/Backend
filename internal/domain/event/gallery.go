package event

import "github.com/Doratou/Backend/internal/domain/enum"

// GalleryMediaItemSnapshot describes a single uploaded gallery media item in a batch.
type GalleryMediaItemSnapshot struct {
	MediaID int64
	Kind    enum.GalleryMediaKind
}

// GalleryMediaAdded is raised after one or more media items are added to a group gallery album.
type GalleryMediaAdded struct {
	BaseEvent
	GroupID        int64
	AlbumID        int64
	UploaderUserID int64
	Items          []GalleryMediaItemSnapshot
}

func (GalleryMediaAdded) EventType() EventType { return "gallery.media_added" }
