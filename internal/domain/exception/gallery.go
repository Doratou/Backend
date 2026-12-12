package exception

import "net/http"

var (
	ErrGalleryForbidden         = &AppError{Code: "GALLERY_FORBIDDEN", Message: "only active group members can access the gallery", HTTPStatus: http.StatusForbidden}
	ErrGalleryFrozen            = &AppError{Code: "GALLERY_FROZEN", Message: "the gallery is read-only while the group is inactive", HTTPStatus: http.StatusConflict}
	ErrGalleryAlbumNotFound     = &AppError{Code: "GALLERY_ALBUM_NOT_FOUND", Message: "album not found in this group", HTTPStatus: http.StatusNotFound}
	ErrGalleryMediaNotFound     = &AppError{Code: "GALLERY_MEDIA_NOT_FOUND", Message: "media not found in this album", HTTPStatus: http.StatusNotFound}
	ErrGalleryEditorRequired    = &AppError{Code: "GALLERY_EDITOR_REQUIRED", Message: "only the album creator or group owner can modify or delete existing gallery content", HTTPStatus: http.StatusForbidden}
	ErrGalleryInvalidAttachment = &AppError{Code: "GALLERY_INVALID_ATTACHMENT", Message: "use your own unattached private gallery file from the same group", HTTPStatus: http.StatusBadRequest}
	ErrGalleryAttachmentUsed    = &AppError{Code: "GALLERY_ATTACHMENT_ALREADY_USED", Message: "this attachment already belongs to gallery content", HTTPStatus: http.StatusConflict}
	ErrGalleryUseMediaEndpoint  = &AppError{Code: "GALLERY_USE_MEDIA_ENDPOINT", Message: "delete published media through its gallery endpoint", HTTPStatus: http.StatusConflict}
	ErrGalleryInvalidMedia      = &AppError{Code: "GALLERY_INVALID_MEDIA", Message: "invalid or unsupported image or MP4 video", HTTPStatus: http.StatusBadRequest}
)
