package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type galleryRepository struct{ db database.Database }

func NewGalleryRepository(db database.Database) repo.GalleryRepository { return &galleryRepository{db} }
func (r *galleryRepository) dbFor(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func galleryLookup(err error, missing *exception.AppError) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return missing
	}
	return settlementPersistenceError(err)
}

func (r *galleryRepository) FindGroup(ctx context.Context, id int64, lock bool) (*entity.Group, error) {
	db := r.dbFor(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var g entity.Group
	err := db.First(&g, id).Error
	return &g, galleryLookup(err, exception.ErrGroupNotFound)
}

func (r *galleryRepository) FindActiveMember(ctx context.Context, groupID, userID int64, lock bool) (*entity.GroupMember, error) {
	db := r.dbFor(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "SHARE"})
	}
	var m entity.GroupMember
	err := db.Preload("User", checklistProfileColumns).Where("group_id=? AND user_id=? AND status=? AND left_at IS NULL", groupID, userID, enum.GroupMemberStatusActive).First(&m).Error
	return &m, galleryLookup(err, exception.ErrGalleryForbidden)
}

func galleryAlbumQuery(db *gorm.DB) *gorm.DB {
	return db.Preload("CreatedByMember.User", checklistProfileColumns)
}

func galleryMediaQuery(db *gorm.DB) *gorm.DB {
	return db.Preload("Attachment").Preload("PreviewAttachment").Preload("CreatedByMember.User", checklistProfileColumns)
}

func (r *galleryRepository) FindAlbum(ctx context.Context, groupID, id int64, lock bool) (*entity.GalleryAlbum, error) {
	db := galleryAlbumQuery(r.dbFor(ctx)).Where("group_id=?", groupID)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var a entity.GalleryAlbum
	err := db.First(&a, id).Error
	return &a, galleryLookup(err, exception.ErrGalleryAlbumNotFound)
}

func gallerySearch(db *gorm.DB, field, search string) *gorm.DB {
	if search != "" {
		search = strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(search)
		db = db.Where(field+" ILIKE ?", "%"+search+"%")
	}
	return db
}

func galleryOrder(f repo.GalleryFilter) string {
	if f.Sort == "oldest" {
		return "id ASC"
	}
	return "id DESC"
}

func (r *galleryRepository) ListAlbums(ctx context.Context, groupID int64, f repo.GalleryFilter) ([]entity.GalleryAlbum, int64, error) {
	db := gallerySearch(r.dbFor(ctx).Model(&entity.GalleryAlbum{}).Where("group_id=?", groupID), "title", f.Search)
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, settlementPersistenceError(err)
	}
	items := make([]entity.GalleryAlbum, 0)
	err := galleryAlbumQuery(db).Order(galleryOrder(f)).Limit(f.Limit).Offset(f.Offset).Find(&items).Error
	return items, total, settlementPersistenceError(err)
}

func (r *galleryRepository) Counts(ctx context.Context, groupID int64) ([]repo.GalleryCounts, error) {
	var counts []repo.GalleryCounts
	err := r.dbFor(ctx).Raw(`SELECT a.id AS album_id, count(f.id) FILTER (WHERE f.type='GALLERY_IMAGE') AS image_count,
 count(f.id) FILTER (WHERE f.type='GALLERY_VIDEO') AS video_count FROM gallery_albums a
 LEFT JOIN gallery_media m ON m.album_id=a.id AND m.deleted_at IS NULL
 LEFT JOIN attachments f ON f.id=m.attachment_id AND f.deleted_at IS NULL
 WHERE a.group_id=? AND a.deleted_at IS NULL GROUP BY a.id`, groupID).Scan(&counts).Error
	return counts, settlementPersistenceError(err)
}

func (r *galleryRepository) CreateAlbum(ctx context.Context, a *entity.GalleryAlbum) error {
	return settlementPersistenceError(r.dbFor(ctx).Omit(clause.Associations).Create(a).Error)
}

func (r *galleryRepository) Covers(ctx context.Context, ids []int64) (map[int64]*entity.GalleryMedia, error) {
	result := map[int64]*entity.GalleryMedia{}
	if len(ids) == 0 {
		return result, nil
	}
	var selected []int64
	err := r.dbFor(ctx).Raw(`SELECT DISTINCT ON (m.album_id) m.id FROM gallery_media m
 JOIN gallery_albums a ON a.id=m.album_id AND a.deleted_at IS NULL
 JOIN attachments f ON f.id=m.attachment_id AND f.deleted_at IS NULL
 WHERE m.album_id IN ? AND m.deleted_at IS NULL
 ORDER BY m.album_id, (m.id=a.cover_media_id) DESC NULLS LAST, (f.type='GALLERY_IMAGE') DESC, m.id ASC`, ids).Scan(&selected).Error
	if err != nil {
		return nil, settlementPersistenceError(err)
	}
	if len(selected) == 0 {
		return result, nil
	}
	var media []entity.GalleryMedia
	if err = galleryMediaQuery(r.dbFor(ctx)).Where("id IN ?", selected).Find(&media).Error; err != nil {
		return nil, settlementPersistenceError(err)
	}
	for i := range media {
		result[media[i].AlbumID] = &media[i]
	}
	return result, nil
}

func (r *galleryRepository) UpdateAlbum(ctx context.Context, a *entity.GalleryAlbum) error {
	a.UpdatedAt = time.Now()
	return settlementPersistenceError(r.dbFor(ctx).Model(a).Updates(map[string]any{"title": a.Title, "description": a.Description, "cover_media_id": a.CoverMediaID, "updated_at": a.UpdatedAt}).Error)
}

func (r *galleryRepository) FindMedia(ctx context.Context, albumID, id int64, lock bool) (*entity.GalleryMedia, error) {
	db := galleryMediaQuery(r.dbFor(ctx)).Where("album_id=?", albumID)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var m entity.GalleryMedia
	err := db.First(&m, id).Error
	return &m, galleryLookup(err, exception.ErrGalleryMediaNotFound)
}

func (r *galleryRepository) FindMediaByAttachment(ctx context.Context, id int64) (*entity.GalleryMedia, error) {
	var m entity.GalleryMedia
	// Include deleted bindings: attachment IDs must never be republished after deletion.
	err := r.dbFor(ctx).Unscoped().Where("attachment_id=? OR preview_attachment_id=?", id, id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &m, settlementPersistenceError(err)
}

func (r *galleryRepository) ListMedia(ctx context.Context, albumID int64, f repo.GalleryFilter) ([]entity.GalleryMedia, int64, error) {
	db := r.dbFor(ctx).Model(&entity.GalleryMedia{}).Where("album_id=?", albumID).Where("EXISTS (SELECT 1 FROM attachments f WHERE f.id=gallery_media.attachment_id AND f.deleted_at IS NULL)")
	db = gallerySearch(db, "title", f.Search)
	if f.Kind != "" {
		t := enum.AttachmentTypeGalleryImage
		if f.Kind == "VIDEO" {
			t = enum.AttachmentTypeGalleryVideo
		}
		db = db.Where("EXISTS (SELECT 1 FROM attachments f WHERE f.id=gallery_media.attachment_id AND f.type=?)", t)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, settlementPersistenceError(err)
	}
	items := make([]entity.GalleryMedia, 0)
	err := galleryMediaQuery(db).Order(galleryOrder(f)).Limit(f.Limit).Offset(f.Offset).Find(&items).Error
	return items, total, settlementPersistenceError(err)
}

func (r *galleryRepository) FindAttachmentsForUpdate(ctx context.Context, ids []int64) ([]*entity.Attachment, error) {
	var items []*entity.Attachment
	err := r.dbFor(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).Order("id").Find(&items).Error
	return items, settlementPersistenceError(err)
}

func (r *galleryRepository) Navigation(ctx context.Context, albumID, mediaID int64) (repo.GalleryNavigation, error) {
	var n repo.GalleryNavigation
	err := r.dbFor(ctx).Raw(`SELECT position,total,previous_media_id,next_media_id FROM (
 SELECT m.id, row_number() OVER (ORDER BY m.id DESC) AS position, count(*) OVER () AS total,
 lag(m.id) OVER (ORDER BY m.id DESC) AS previous_media_id,
 lead(m.id) OVER (ORDER BY m.id DESC) AS next_media_id
 FROM gallery_media m JOIN attachments f ON f.id=m.attachment_id AND f.deleted_at IS NULL
 WHERE m.album_id=? AND m.deleted_at IS NULL) ordered WHERE id=?`, albumID, mediaID).Scan(&n).Error
	return n, settlementPersistenceError(err)
}

func (r *galleryRepository) CreatePreview(ctx context.Context, a *entity.Attachment) error {
	return settlementPersistenceError(r.dbFor(ctx).Omit(clause.Associations).Create(a).Error)
}

func (r *galleryRepository) UpdateDimensions(ctx context.Context, a *entity.Attachment) error {
	return settlementPersistenceError(r.dbFor(ctx).Model(a).Updates(map[string]any{"width": a.Width, "height": a.Height}).Error)
}

func (r *galleryRepository) CreateMedia(ctx context.Context, m *entity.GalleryMedia) error {
	return settlementPersistenceError(r.dbFor(ctx).Omit(clause.Associations).Create(m).Error)
}

func (r *galleryRepository) UpdateMedia(ctx context.Context, m *entity.GalleryMedia) error {
	m.UpdatedAt = time.Now()
	return settlementPersistenceError(r.dbFor(ctx).Model(m).Updates(map[string]any{"title": m.Title, "description": m.Description, "rotation": m.Rotation, "updated_at": m.UpdatedAt}).Error)
}

func (r *galleryRepository) DeleteMedia(ctx context.Context, m *entity.GalleryMedia) error {
	db := r.dbFor(ctx)
	ids := []int64{m.AttachmentID}
	if m.PreviewAttachmentID != nil {
		ids = append(ids, *m.PreviewAttachmentID)
	}
	attachments, err := r.FindAttachmentsForUpdate(ctx, ids)
	if err != nil {
		return err
	}
	keys := []string{}
	for _, a := range attachments {
		if a.ObjectKey != nil {
			keys = append(keys, *a.ObjectKey)
		}
		if a.ThumbnailObjectKey != nil {
			keys = append(keys, *a.ThumbnailObjectKey)
		}
	}
	if err = r.EnqueueDeletions(ctx, keys); err != nil {
		return err
	}
	if err = db.Model(&entity.GalleryAlbum{}).Where("id=? AND cover_media_id=?", m.AlbumID, m.ID).Update("cover_media_id", nil).Error; err != nil {
		return settlementPersistenceError(err)
	}
	if err = db.Where("id IN ?", ids).Delete(&entity.Attachment{}).Error; err != nil {
		return settlementPersistenceError(err)
	}
	return settlementPersistenceError(db.Delete(m).Error)
}

func (r *galleryRepository) DeleteAlbum(ctx context.Context, a *entity.GalleryAlbum) error {
	var media []entity.GalleryMedia
	if err := r.dbFor(ctx).Where("album_id=?", a.ID).Order("id").Find(&media).Error; err != nil {
		return settlementPersistenceError(err)
	}
	for i := range media {
		if err := r.DeleteMedia(ctx, &media[i]); err != nil {
			return err
		}
	}
	return settlementPersistenceError(r.dbFor(ctx).Delete(a).Error)
}

func (r *galleryRepository) EnqueueDeletions(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	items := make([]entity.GalleryFileDeletion, 0, len(keys))
	seen := map[string]bool{}
	for _, k := range keys {
		if k != "" && !seen[k] {
			seen[k] = true
			items = append(items, entity.GalleryFileDeletion{ObjectKey: k})
		}
	}
	if len(items) == 0 {
		return nil
	}
	return settlementPersistenceError(r.dbFor(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&items).Error)
}

func (r *galleryRepository) PendingDeletions(ctx context.Context, n int) ([]string, error) {
	var keys []string
	err := r.dbFor(ctx).Model(&entity.GalleryFileDeletion{}).Order("created_at,object_key").Limit(n).Pluck("object_key", &keys).Error
	return keys, settlementPersistenceError(err)
}

func (r *galleryRepository) CompleteDeletions(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return settlementPersistenceError(r.dbFor(ctx).Where("object_key IN ?", keys).Delete(&entity.GalleryFileDeletion{}).Error)
}
