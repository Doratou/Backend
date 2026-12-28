package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	storage "github.com/Doratou/Backend/internal/domain/repository/storage"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/google/uuid"
)

type GalleryService struct {
	repo              repo.GalleryRepository
	plans             repo.GroupPlanRepository
	writeTrx, readTrx database.TrxManager
	files             storage.StorageRepository
	avatars           adapter.AttachmentURLResolver
	inspector         adapter.GalleryMediaInspector
	limits            *bootstrap.Constant
	eventPub          event.Publisher
}

var _ adapter.GalleryService = (*GalleryService)(nil)

func NewGalleryService(r repo.GalleryRepository, plans repo.GroupPlanRepository, write, read database.TrxManager, files storage.StorageRepository, avatars adapter.AttachmentURLResolver, inspector adapter.GalleryMediaInspector, limits *bootstrap.Constant, eventPub event.Publisher) *GalleryService {
	event.Register(eventPub, event.GalleryMediaAdded{})
	return &GalleryService{repo: r, plans: plans, writeTrx: write, readTrx: read, files: files, avatars: avatars, inspector: inspector, limits: limits, eventPub: eventPub}
}

func galleryText(s string, required bool, maxLength int) (string, error) {
	s = strings.TrimSpace(s)
	if required && s == "" || !utf8.ValidString(s) || strings.ContainsRune(s, 0) || utf8.RuneCountInString(s) > maxLength {
		return "", exception.ErrBadRequest
	}
	return s, nil
}

func galleryFilter(q dto.GalleryListRequest) (repo.GalleryFilter, error) {
	if q.Page == 0 {
		q.Page = 1
	}
	if q.Limit == 0 {
		q.Limit = 20
	}
	if q.Sort == "" {
		q.Sort = "newest"
	}
	search, err := galleryText(q.Search, false, 100)
	if err != nil || q.Page < 1 || q.Limit < 1 || q.Limit > 100 || q.Page-1 > math.MaxInt/q.Limit || q.Sort != "newest" && q.Sort != "oldest" || q.Kind != "" && q.Kind != enum.GalleryMediaImage && q.Kind != enum.GalleryMediaVideo {
		return repo.GalleryFilter{}, exception.ErrBadRequest
	}
	return repo.GalleryFilter{Search: search, Kind: string(q.Kind), Sort: q.Sort, Limit: q.Limit, Offset: (q.Page - 1) * q.Limit}, nil
}

func (s *GalleryService) access(ctx context.Context, userID, groupID int64, write bool, action groupadmin.Action, fn func(context.Context, *entity.Group, *entity.GroupMember) error) error {
	if userID <= 0 || groupID <= 0 {
		return exception.ErrBadRequest
	}
	trx := s.readTrx
	if write {
		trx = s.writeTrx
	}
	return trx.WithTransaction(ctx, func(tx context.Context) error {
		g, err := s.repo.FindGroup(tx, groupID, write)
		if err != nil {
			return err
		}
		if groupadmin.Allows(tx, userID, groupID, action) {
			if write && !g.IsActiveAt(time.Now()) {
				return exception.ErrGalleryFrozen
			}
			return fn(tx, g, &entity.GroupMember{UserID: userID})
		}
		if groupadmin.IsScoped(tx) {
			return exception.ErrForbiddenRole
		}
		m, err := s.repo.FindActiveMember(tx, groupID, userID, write)
		if err != nil {
			return err
		}
		if m.User == nil || m.User.Status != enum.UserStatusActive {
			return exception.ErrUserInactive
		}
		if write && !g.IsActiveAt(time.Now()) {
			return exception.ErrGalleryFrozen
		}
		return fn(tx, g, m)
	})
}

func galleryEditor(g *entity.Group, a *entity.GalleryAlbum, m *entity.GroupMember) bool {
	return g.CreatedByUserID == m.UserID || a.CreatedByMemberID == m.ID
}

func (s *GalleryService) change(ctx context.Context, userID, groupID int64, action groupadmin.Action, fn func(context.Context, *entity.Group, *entity.GroupMember, *[]string) error) error {
	var uploaded []string
	err := s.access(ctx, userID, groupID, true, action, func(tx context.Context, g *entity.Group, m *entity.GroupMember) error { return fn(tx, g, m, &uploaded) })
	if err != nil && len(uploaded) > 0 {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if deleteErr := s.files.DeleteFilesBatch(cleanup, uploaded); deleteErr != nil {
			log := domainlogger.FromContext(ctx)
			fields := []domainlogger.Field{domainlogger.Int64("group_id", groupID), domainlogger.Int("object_count", len(uploaded))}
			if queueErr := s.repo.EnqueueDeletions(cleanup, uploaded); queueErr != nil {
				log.Error(cleanup, "gallery rollback cleanup could not be queued", append(fields,
					domainlogger.String("event", "gallery.rollback_cleanup_failed"), domainlogger.Error(queueErr))...)
			} else {
				log.Warn(cleanup, "gallery rollback cleanup queued for retry", append(fields,
					domainlogger.String("event", "gallery.rollback_cleanup_queued"), domainlogger.Error(deleteErr))...)
			}
		}
	}
	return err
}

func (s *GalleryService) ListAlbums(ctx context.Context, userID, groupID int64, q dto.GalleryListRequest) (*dto.GalleryAlbumsResponse, error) {
	f, err := galleryFilter(q)
	if err != nil || q.Kind != "" {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryAlbumsResponse
	err = s.access(ctx, userID, groupID, false, groupadmin.Read, func(tx context.Context, g *entity.Group, m *entity.GroupMember) error {
		albums, total, err := s.repo.ListAlbums(tx, groupID, f)
		if err != nil {
			return err
		}
		counts, err := s.repo.Counts(tx, groupID)
		if err != nil {
			return err
		}
		usage, err := s.plans.Usage(tx, groupID)
		if err != nil {
			return err
		}
		capacity := g.BaseStorageBytes + g.PremiumStorageBytes
		out = &dto.GalleryAlbumsResponse{GroupID: g.ID, ViewerMemberID: m.ID, IsFrozen: !g.IsActiveAt(time.Now()), CanCreateAlbum: m.ID != 0 && g.IsActiveAt(time.Now()), Items: make([]dto.GalleryAlbumResponse, 0, len(albums)), Pagination: dto.GalleryPaginationResponse{Page: f.Offset/f.Limit + 1, Limit: f.Limit, Total: total}, Storage: dto.GalleryStorageResponse{LimitBytes: capacity, UsedBytes: usage.StorageUsedBytes, AvailableBytes: max(0, capacity-usage.StorageUsedBytes), MaxImageBytes: s.limits.Attachment.MaxGalleryImageSize, MaxVideoBytes: s.limits.Attachment.MaxGalleryVideoSize}}
		for _, c := range counts {
			out.Summary.AlbumCount++
			out.Summary.ImageCount += c.ImageCount
			out.Summary.VideoCount += c.VideoCount
		}
		out.Summary.MediaCount = out.Summary.ImageCount + out.Summary.VideoCount
		ids := make([]int64, 0, len(albums))
		for _, a := range albums {
			ids = append(ids, a.ID)
		}
		covers, err := s.repo.Covers(tx, ids)
		if err != nil {
			return err
		}
		people := make([]*entity.GroupMember, 0, len(albums))
		for _, a := range albums {
			people = append(people, a.CreatedByMember)
		}
		avatars, err := s.avatarURLs(tx, userID, people)
		if err != nil {
			return err
		}
		urls, err := s.mediaURLs(tx, coversSlice(covers))
		if err != nil {
			return err
		}
		for i := range albums {
			a := &albums[i]
			out.Items = append(out.Items, s.albumDTO(g, m, a, counts, covers[a.ID], urls, avatars))
		}
		return nil
	})
	return out, err
}

func coversSlice(covers map[int64]*entity.GalleryMedia) []*entity.GalleryMedia {
	out := make([]*entity.GalleryMedia, 0, len(covers))
	for _, m := range covers {
		out = append(out, m)
	}
	return out
}

func (s *GalleryService) CreateAlbum(ctx context.Context, userID, groupID int64, q dto.CreateGalleryAlbumRequest) (*dto.GalleryAlbumResponse, error) {
	title, err := galleryText(q.Title, true, 200)
	if err != nil {
		return nil, err
	}
	desc, err := galleryText(q.Description, false, 2000)
	if err != nil {
		return nil, err
	}
	if len(q.Items) > 20 {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryAlbumResponse
	var addedMedia []entity.GalleryMedia
	err = s.change(ctx, userID, groupID, 0, func(tx context.Context, g *entity.Group, m *entity.GroupMember, uploaded *[]string) error {
		a := &entity.GalleryAlbum{GroupID: groupID, CreatedByMemberID: m.ID, CreatedByMember: m, Title: title, Description: desc}
		if err := s.repo.CreateAlbum(tx, a); err != nil {
			return err
		}
		if len(q.Items) > 0 {
			var e error
			addedMedia, e = s.add(tx, g, m, a, q.Items, uploaded)
			if e != nil {
				return e
			}
		}
		var e error
		out, e = s.albumResponse(tx, g, m, a)
		return e
	})
	if err == nil {
		logGalleryChange(ctx, "gallery.album_created", userID, groupID, out.ID, domainlogger.Int("media_count", len(q.Items)))
		if len(addedMedia) > 0 {
			if pubErr := event.Publish(ctx, s.eventPub, toGalleryMediaAddedEvent(groupID, out.ID, userID, addedMedia)); pubErr != nil {
				log.Printf("[EVENTBUS WARNING] failed to publish GalleryMediaAdded for album %d: %v", out.ID, pubErr)
			}
		}
	}
	return out, err
}

func (s *GalleryService) GetAlbum(ctx context.Context, userID, groupID, albumID int64) (*dto.GalleryAlbumResponse, error) {
	if albumID <= 0 {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryAlbumResponse
	err := s.access(ctx, userID, groupID, false, groupadmin.Read, func(tx context.Context, g *entity.Group, m *entity.GroupMember) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, false)
		if e != nil {
			return e
		}
		out, e = s.albumResponse(tx, g, m, a)
		return e
	})
	return out, err
}

func (s *GalleryService) UpdateAlbum(ctx context.Context, userID, groupID, albumID int64, q dto.UpdateGalleryAlbumRequest) (*dto.GalleryAlbumResponse, error) {
	if albumID <= 0 || q.Title == nil && q.Description == nil && q.CoverMediaID == nil {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryAlbumResponse
	err := s.change(ctx, userID, groupID, 0, func(tx context.Context, g *entity.Group, m *entity.GroupMember, _ *[]string) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, true)
		if e != nil {
			return e
		}
		if !galleryEditor(g, a, m) {
			return exception.ErrGalleryEditorRequired
		}
		if q.Title != nil {
			a.Title, e = galleryText(*q.Title, true, 200)
			if e != nil {
				return e
			}
		}
		if q.Description != nil {
			a.Description, e = galleryText(*q.Description, false, 2000)
			if e != nil {
				return e
			}
		}
		if q.CoverMediaID != nil {
			if *q.CoverMediaID < 0 {
				return exception.ErrBadRequest
			}
			a.CoverMediaID = nil
			if *q.CoverMediaID > 0 {
				cover, err := s.repo.FindMedia(tx, a.ID, *q.CoverMediaID, false)
				if err != nil {
					return err
				}
				if cover.Attachment == nil {
					return exception.ErrGalleryMediaNotFound
				}
				a.CoverMediaID = q.CoverMediaID
			}
		}
		if e = s.repo.UpdateAlbum(tx, a); e != nil {
			return e
		}
		out, e = s.albumResponse(tx, g, m, a)
		return e
	})
	if err == nil {
		logGalleryChange(ctx, "gallery.album_updated", userID, groupID, albumID)
	}
	return out, err
}

func (s *GalleryService) DeleteAlbum(ctx context.Context, userID, groupID, albumID int64) error {
	if albumID <= 0 {
		return exception.ErrBadRequest
	}
	err := s.change(ctx, userID, groupID, groupadmin.DeleteGalleryAlbum, func(tx context.Context, g *entity.Group, m *entity.GroupMember, _ *[]string) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, true)
		if e != nil {
			return e
		}
		if !galleryEditor(g, a, m) && !groupadmin.Allows(tx, userID, groupID, groupadmin.DeleteGalleryAlbum) {
			return exception.ErrGalleryEditorRequired
		}
		return s.repo.DeleteAlbum(tx, a)
	})
	if err == nil {
		logGalleryChange(ctx, "gallery.album_deleted", userID, groupID, albumID)
	}
	return err
}

func (s *GalleryService) ListMedia(ctx context.Context, userID, groupID, albumID int64, q dto.GalleryListRequest) (*dto.GalleryMediaListResponse, error) {
	f, err := galleryFilter(q)
	if err != nil || albumID <= 0 {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryMediaListResponse
	err = s.access(ctx, userID, groupID, false, groupadmin.Read, func(tx context.Context, g *entity.Group, m *entity.GroupMember) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, false)
		if e != nil {
			return e
		}
		items, total, e := s.repo.ListMedia(tx, albumID, f)
		if e != nil {
			return e
		}
		out, e = s.mediaListResponse(tx, g, m, a, items)
		if e != nil {
			return e
		}
		out.Pagination = dto.GalleryPaginationResponse{Page: f.Offset/f.Limit + 1, Limit: f.Limit, Total: total}
		return nil
	})
	return out, err
}

func (s *GalleryService) AddMedia(ctx context.Context, userID, groupID, albumID int64, q dto.AddGalleryMediaRequest) (*dto.GalleryMediaListResponse, error) {
	if albumID <= 0 || len(q.Items) < 1 || len(q.Items) > 20 {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryMediaListResponse
	var addedMedia []entity.GalleryMedia
	err := s.change(ctx, userID, groupID, 0, func(tx context.Context, g *entity.Group, m *entity.GroupMember, uploaded *[]string) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, true)
		if e != nil {
			return e
		}
		addedMedia, e = s.add(tx, g, m, a, q.Items, uploaded)
		if e != nil {
			return e
		}
		out, e = s.mediaListResponse(tx, g, m, a, addedMedia)
		return e
	})
	if err == nil {
		logGalleryChange(ctx, "gallery.media_added", userID, groupID, albumID, domainlogger.Int("media_count", len(out.Items)))
		if len(addedMedia) > 0 {
			if pubErr := event.Publish(ctx, s.eventPub, toGalleryMediaAddedEvent(groupID, albumID, userID, addedMedia)); pubErr != nil {
				log.Printf("[EVENTBUS WARNING] failed to publish GalleryMediaAdded for album %d: %v", albumID, pubErr)
			}
		}
	}
	return out, err
}

func toGalleryMediaAddedEvent(groupID, albumID, uploaderUserID int64, items []entity.GalleryMedia) event.GalleryMediaAdded {
	snapshots := make([]event.GalleryMediaItemSnapshot, 0, len(items))
	for _, item := range items {
		kind := enum.GalleryMediaImage
		if (item.Attachment != nil && item.Attachment.Type == enum.AttachmentTypeGalleryVideo) || item.DurationMS != nil {
			kind = enum.GalleryMediaVideo
		}
		snapshots = append(snapshots, event.GalleryMediaItemSnapshot{
			MediaID: item.ID,
			Kind:    kind,
		})
	}
	return event.GalleryMediaAdded{
		BaseEvent:      event.BaseEvent{At: time.Now().UTC()},
		GroupID:        groupID,
		AlbumID:        albumID,
		UploaderUserID: uploaderUserID,
		Items:          snapshots,
	}
}

func (s *GalleryService) add(ctx context.Context, g *entity.Group, member *entity.GroupMember, a *entity.GalleryAlbum, inputs []dto.GalleryMediaInput, uploaded *[]string) ([]entity.GalleryMedia, error) {
	ids := make([]int64, 0, len(inputs))
	seen := map[int64]bool{}
	for i := range inputs {
		var e error
		inputs[i].Title, e = galleryText(inputs[i].Title, true, 200)
		if e != nil {
			return nil, e
		}
		inputs[i].Description, e = galleryText(inputs[i].Description, false, 2000)
		if e != nil {
			return nil, e
		}
		id := inputs[i].AttachmentID
		if id <= 0 || seen[id] {
			return nil, exception.ErrBadRequest
		}
		seen[id] = true
		ids = append(ids, id)
		if inputs[i].PreviewAttachmentID != nil {
			id = *inputs[i].PreviewAttachmentID
			if id <= 0 || seen[id] {
				return nil, exception.ErrBadRequest
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	attachments, err := s.repo.FindAttachmentsForUpdate(ctx, ids)
	if err != nil {
		return nil, err
	}
	if len(attachments) != len(ids) {
		return nil, exception.ErrGalleryInvalidAttachment
	}
	byID := map[int64]*entity.Attachment{}
	for _, att := range attachments {
		byID[att.ID] = att
		if att.UploadedByUserID == nil || *att.UploadedByUserID != member.UserID || att.GroupID == nil || *att.GroupID != g.ID || att.IsPublic || !isGalleryAttachment(att.Type) || att.ExpenseID != nil || att.SettlementID != nil || att.ObjectKey == nil || att.MimeType == nil || att.FileSizeBytes == nil {
			return nil, exception.ErrGalleryInvalidAttachment
		}
		bound, e := s.repo.FindMediaByAttachment(ctx, att.ID)
		if e != nil {
			return nil, e
		}
		if bound != nil {
			return nil, exception.ErrGalleryAttachmentUsed
		}
		limit := s.limits.Attachment.MaxGalleryImageSize
		if att.Type == enum.AttachmentTypeGalleryVideo {
			limit = s.limits.Attachment.MaxGalleryVideoSize
		}
		if *att.FileSizeBytes <= 0 || *att.FileSizeBytes > limit {
			return nil, exception.ErrFileTooLarge
		}
		if att.Type == enum.AttachmentTypeGalleryImage && !strings.HasPrefix(*att.MimeType, "image/") || att.Type == enum.AttachmentTypeGalleryVideo && *att.MimeType != "video/mp4" {
			return nil, exception.ErrGalleryInvalidMedia
		}
	}
	items := make([]entity.GalleryMedia, 0, len(inputs))
	for _, input := range inputs {
		att := byID[input.AttachmentID]
		if input.PreviewAttachmentID != nil && (att.Type != enum.AttachmentTypeGalleryVideo || byID[*input.PreviewAttachmentID].Type != enum.AttachmentTypeGalleryImage) {
			return nil, exception.ErrGalleryInvalidAttachment
		}
		file, e := s.files.DownloadFile(ctx, *att.ObjectKey)
		if e != nil {
			return nil, exception.Wrap(exception.ErrStorageUnavailable, e)
		}
		info, e := s.inspector.Inspect(ctx, file, *att.MimeType, *att.FileSizeBytes)
		file.Close()
		if e != nil {
			return nil, exception.Wrap(exception.ErrGalleryInvalidMedia, e)
		}
		att.Width, att.Height = &info.Width, &info.Height
		if e = s.repo.UpdateDimensions(ctx, att); e != nil {
			return nil, e
		}
		item := entity.GalleryMedia{GroupID: g.ID, AlbumID: a.ID, AttachmentID: att.ID, Attachment: att, CreatedByMemberID: member.ID, CreatedByMember: member, Title: input.Title, Description: input.Description, DurationMS: info.DurationMS}
		if len(info.PreviewJPEG) > 0 {
			key := "attachments/gallery_previews/" + uuid.NewString() + ".jpg"
			*uploaded = append(*uploaded, key)
			if _, e = s.files.UploadFile(ctx, key, bytes.NewReader(info.PreviewJPEG), int64(len(info.PreviewJPEG)), "image/jpeg"); e != nil {
				return nil, exception.Wrap(exception.ErrStorageUnavailable, e)
			}
			name, mime, size := "preview.jpg", "image/jpeg", int64(len(info.PreviewJPEG))
			preview := &entity.Attachment{GroupID: &g.ID, UploadedByUserID: &member.UserID, Type: enum.AttachmentTypeGalleryImage, ObjectKey: &key, OriginalFilename: &name, MimeType: &mime, FileSizeBytes: &size}
			if e = s.repo.CreatePreview(ctx, preview); e != nil {
				return nil, e
			}
			item.PreviewAttachmentID = &preview.ID
			item.PreviewAttachment = preview
		}
		if input.PreviewAttachmentID != nil {
			preview := byID[*input.PreviewAttachmentID]
			file, err := s.files.DownloadFile(ctx, *preview.ObjectKey)
			if err != nil {
				return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
			}
			meta, err := s.inspector.Inspect(ctx, file, *preview.MimeType, *preview.FileSizeBytes)
			file.Close()
			if err != nil {
				return nil, exception.Wrap(exception.ErrGalleryInvalidMedia, err)
			}
			preview.Width, preview.Height = &meta.Width, &meta.Height
			if err = s.repo.UpdateDimensions(ctx, preview); err != nil {
				return nil, err
			}
			item.PreviewAttachmentID = &preview.ID
			item.PreviewAttachment = preview
		}
		if e = s.repo.CreateMedia(ctx, &item); e != nil {
			return nil, e
		}
		items = append(items, item)
	}
	if err = s.repo.UpdateAlbum(ctx, a); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *GalleryService) GetMedia(ctx context.Context, userID, groupID, albumID, mediaID int64) (*dto.GalleryMediaResponse, error) {
	if albumID <= 0 || mediaID <= 0 {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryMediaResponse
	err := s.access(ctx, userID, groupID, false, groupadmin.Read, func(tx context.Context, g *entity.Group, m *entity.GroupMember) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, false)
		if e != nil {
			return e
		}
		item, e := s.repo.FindMedia(tx, albumID, mediaID, false)
		if e != nil {
			return e
		}
		response, e := s.mediaListResponse(tx, g, m, a, []entity.GalleryMedia{*item})
		if e == nil {
			out = &response.Items[0]
			n, err := s.repo.Navigation(tx, albumID, mediaID)
			if err != nil {
				return err
			}
			out.Navigation = &dto.GalleryNavigationResponse{Position: n.Position, Total: n.Total, PreviousMediaID: n.PreviousMediaID, NextMediaID: n.NextMediaID}
		}
		return e
	})
	return out, err
}

func (s *GalleryService) UpdateMedia(ctx context.Context, userID, groupID, albumID, mediaID int64, q dto.UpdateGalleryMediaRequest) (*dto.GalleryMediaResponse, error) {
	if albumID <= 0 || mediaID <= 0 || q.Title == nil && q.Description == nil && q.Rotation == nil {
		return nil, exception.ErrBadRequest
	}
	if q.Rotation != nil && (*q.Rotation < 0 || *q.Rotation > 270 || *q.Rotation%90 != 0) {
		return nil, exception.ErrBadRequest
	}
	var out *dto.GalleryMediaResponse
	err := s.change(ctx, userID, groupID, 0, func(tx context.Context, g *entity.Group, m *entity.GroupMember, _ *[]string) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, true)
		if e != nil {
			return e
		}
		if !galleryEditor(g, a, m) {
			return exception.ErrGalleryEditorRequired
		}
		item, e := s.repo.FindMedia(tx, albumID, mediaID, true)
		if e != nil {
			return e
		}
		if q.Title != nil {
			item.Title, e = galleryText(*q.Title, true, 200)
			if e != nil {
				return e
			}
		}
		if q.Description != nil {
			item.Description, e = galleryText(*q.Description, false, 2000)
			if e != nil {
				return e
			}
		}
		if q.Rotation != nil {
			item.Rotation = *q.Rotation
		}
		if e = s.repo.UpdateMedia(tx, item); e != nil {
			return e
		}
		if e = s.repo.UpdateAlbum(tx, a); e != nil {
			return e
		}
		response, e := s.mediaListResponse(tx, g, m, a, []entity.GalleryMedia{*item})
		if e == nil {
			out = &response.Items[0]
		}
		return e
	})
	if err == nil {
		logGalleryChange(ctx, "gallery.media_updated", userID, groupID, albumID, domainlogger.Int64("media_id", mediaID))
	}
	return out, err
}

func (s *GalleryService) DeleteMedia(ctx context.Context, userID, groupID, albumID, mediaID int64) error {
	if albumID <= 0 || mediaID <= 0 {
		return exception.ErrBadRequest
	}
	err := s.change(ctx, userID, groupID, groupadmin.DeleteGalleryMedia, func(tx context.Context, g *entity.Group, m *entity.GroupMember, _ *[]string) error {
		a, e := s.repo.FindAlbum(tx, groupID, albumID, true)
		if e != nil {
			return e
		}
		if !galleryEditor(g, a, m) && !groupadmin.Allows(tx, userID, groupID, groupadmin.DeleteGalleryMedia) {
			return exception.ErrGalleryEditorRequired
		}
		item, e := s.repo.FindMedia(tx, albumID, mediaID, true)
		if e != nil {
			return e
		}
		if e = s.repo.DeleteMedia(tx, item); e != nil {
			return e
		}
		if a.CoverMediaID != nil && *a.CoverMediaID == item.ID {
			a.CoverMediaID = nil
		}
		return s.repo.UpdateAlbum(tx, a)
	})
	if err == nil {
		logGalleryChange(ctx, "gallery.media_deleted", userID, groupID, albumID, domainlogger.Int64("media_id", mediaID))
	}
	return err
}

func logGalleryChange(ctx context.Context, event string, userID, groupID, albumID int64, details ...domainlogger.Field) {
	fields := []domainlogger.Field{
		domainlogger.String("event", event), domainlogger.Int64("user_id", userID),
		domainlogger.Int64("group_id", groupID), domainlogger.Int64("album_id", albumID),
		domainlogger.Bool("admin_moderation", groupadmin.IsScoped(ctx)),
	}
	domainlogger.FromContext(ctx).Info(ctx, "gallery change applied", append(fields, details...)...)
}

func (s *GalleryService) avatarURLs(ctx context.Context, userID int64, people []*entity.GroupMember) (map[int64]string, error) {
	ids := []int64{}
	seen := map[int64]bool{}
	for _, m := range people {
		if m != nil && m.User != nil && m.User.AvatarAttachmentID != nil && !seen[*m.User.AvatarAttachmentID] {
			id := *m.User.AvatarAttachmentID
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || s.avatars == nil {
		return map[int64]string{}, nil
	}
	urls, err := s.avatars.ResolveAccessURLs(ctx, userID, ids)
	if errors.Is(err, exception.ErrStorageUnavailable) {
		return map[int64]string{}, nil
	}
	return urls, err
}

func galleryPerson(m *entity.GroupMember, urls map[int64]string) *dto.GalleryPersonResponse {
	if m == nil {
		return nil
	}
	p := &dto.GalleryPersonResponse{MemberID: m.ID, UserID: m.UserID, IsFormerMember: !m.IsActive()}
	if m.User != nil {
		p.Name = m.User.Name
		if m.User.AvatarAttachmentID != nil {
			if url := urls[*m.User.AvatarAttachmentID]; url != "" {
				p.AvatarURL = &url
			}
		}
	}
	return p
}

func (s *GalleryService) mediaURLs(ctx context.Context, items []*entity.GalleryMedia) (map[string]string, error) {
	keys := []string{}
	seen := map[string]bool{}
	for _, m := range items {
		for _, a := range []*entity.Attachment{m.Attachment, m.PreviewAttachment} {
			if a != nil && a.ObjectKey != nil && !seen[*a.ObjectKey] {
				seen[*a.ObjectKey] = true
				keys = append(keys, *a.ObjectKey)
			}
		}
	}
	if len(keys) == 0 {
		return map[string]string{}, nil
	}
	urls, err := s.files.GetPresignedURLsBatch(ctx, keys, s.limits.Attachment.DefaultPresignedTTL)
	if err != nil {
		return nil, exception.Wrap(exception.ErrStorageUnavailable, err)
	}
	for _, k := range keys {
		if urls[k] == "" {
			return nil, exception.ErrStorageUnavailable
		}
	}
	return urls, nil
}

func mediaURL(m *entity.GalleryMedia, urls map[string]string, preview bool) *string {
	if m == nil {
		return nil
	}
	a := m.Attachment
	if preview && m.PreviewAttachment != nil {
		a = m.PreviewAttachment
	}
	if a == nil || a.ObjectKey == nil {
		return nil
	}
	if preview && a.Type == enum.AttachmentTypeGalleryVideo {
		return nil
	}
	url := urls[*a.ObjectKey]
	if url == "" {
		return nil
	}
	return &url
}

func (s *GalleryService) albumDTO(g *entity.Group, viewer *entity.GroupMember, a *entity.GalleryAlbum, counts []repo.GalleryCounts, cover *entity.GalleryMedia, urls map[string]string, avatars map[int64]string) dto.GalleryAlbumResponse {
	write := g.IsActiveAt(time.Now())
	out := dto.GalleryAlbumResponse{ID: a.ID, GroupID: g.ID, Title: a.Title, Description: a.Description, CreatedBy: galleryPerson(a.CreatedByMember, avatars), CanAddMedia: write, CanEdit: write && galleryEditor(g, a, viewer), CanDelete: write && galleryEditor(g, a, viewer), IsFrozen: !write, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}
	if viewer.ID == 0 {
		out.CanAddMedia, out.CanEdit, out.CanDelete = false, false, write
	}
	out.URLExpiresInSeconds = int64(s.limits.Attachment.DefaultPresignedTTL.Seconds())
	for _, c := range counts {
		if c.AlbumID == a.ID {
			out.ImageCount = c.ImageCount
			out.VideoCount = c.VideoCount
			out.MediaCount = c.ImageCount + c.VideoCount
			break
		}
	}
	if cover != nil {
		out.CoverMediaID = &cover.ID
		out.CoverURL = mediaURL(cover, urls, true)
		out.CoverRotation = cover.Rotation
		kind := enum.GalleryMediaImage
		if cover.Attachment != nil && cover.Attachment.Type == enum.AttachmentTypeGalleryVideo {
			kind = enum.GalleryMediaVideo
		}
		out.CoverKind = &kind
	}
	return out
}

func (s *GalleryService) albumResponse(ctx context.Context, g *entity.Group, m *entity.GroupMember, a *entity.GalleryAlbum) (*dto.GalleryAlbumResponse, error) {
	counts, e := s.repo.Counts(ctx, g.ID)
	if e != nil {
		return nil, e
	}
	covers, e := s.repo.Covers(ctx, []int64{a.ID})
	if e != nil {
		return nil, e
	}
	avatars, e := s.avatarURLs(ctx, m.UserID, []*entity.GroupMember{a.CreatedByMember})
	if e != nil {
		return nil, e
	}
	urls, e := s.mediaURLs(ctx, coversSlice(covers))
	if e != nil {
		return nil, e
	}
	out := s.albumDTO(g, m, a, counts, covers[a.ID], urls, avatars)
	return &out, nil
}

func (s *GalleryService) mediaListResponse(ctx context.Context, g *entity.Group, viewer *entity.GroupMember, a *entity.GalleryAlbum, items []entity.GalleryMedia) (*dto.GalleryMediaListResponse, error) {
	album, e := s.albumResponse(ctx, g, viewer, a)
	if e != nil {
		return nil, e
	}
	refs := make([]*entity.GalleryMedia, 0, len(items))
	people := make([]*entity.GroupMember, 0, len(items))
	for i := range items {
		refs = append(refs, &items[i])
		people = append(people, items[i].CreatedByMember)
	}
	urls, e := s.mediaURLs(ctx, refs)
	if e != nil {
		return nil, e
	}
	avatars, e := s.avatarURLs(ctx, viewer.UserID, people)
	if e != nil {
		return nil, e
	}
	out := &dto.GalleryMediaListResponse{Album: *album, Items: make([]dto.GalleryMediaResponse, 0, len(items)), Pagination: dto.GalleryPaginationResponse{Page: 1, Limit: len(items), Total: int64(len(items))}}
	for i := range items {
		item := &items[i]
		att := item.Attachment
		if att == nil || att.ObjectKey == nil {
			return nil, exception.ErrGalleryMediaNotFound
		}
		kind := enum.GalleryMediaImage
		if att.Type == enum.AttachmentTypeGalleryVideo {
			kind = enum.GalleryMediaVideo
		}
		access := mediaURL(item, urls, false)
		if access == nil {
			return nil, exception.ErrStorageUnavailable
		}
		out.Items = append(out.Items, dto.GalleryMediaResponse{ID: item.ID, AlbumID: item.AlbumID, AttachmentID: item.AttachmentID, PreviewAttachmentID: item.PreviewAttachmentID, Kind: kind, Title: item.Title, Description: item.Description, OriginalFilename: att.OriginalFilename, MimeType: att.MimeType, FileSizeBytes: att.FileSizeBytes, Width: att.Width, Height: att.Height, DurationMS: item.DurationMS, Rotation: item.Rotation, AccessURL: *access, PreviewURL: mediaURL(item, urls, true), DownloadPath: fmt.Sprintf("/api/v1/attachments/%d/download", att.ID), URLExpiresInSeconds: int64(s.limits.Attachment.DefaultPresignedTTL.Seconds()), CreatedBy: galleryPerson(item.CreatedByMember, avatars), CanEdit: album.CanEdit, CanDelete: album.CanDelete, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt})
	}
	if viewer.ID == 0 {
		for i := range out.Items {
			out.Items[i].DownloadPath = out.Items[i].AccessURL
		}
	}
	return out, nil
}

// RunCleanup is safe to run on multiple application replicas. Object deletion
// is idempotent and failures leave durable work for a later attempt.
func (s *GalleryService) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		cleanup, cancel := context.WithTimeout(ctx, 20*time.Second)
		if err := s.Cleanup(cleanup); err != nil && ctx.Err() == nil {
			domainlogger.FromContext(cleanup).Warn(cleanup, "gallery cleanup will retry",
				domainlogger.String("event", "gallery.cleanup_failed"), domainlogger.Error(err))
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *GalleryService) Cleanup(ctx context.Context) error {
	keys, err := s.repo.PendingDeletions(ctx, 100)
	if err != nil || len(keys) == 0 {
		return err
	}
	if err = s.files.DeleteFilesBatch(ctx, keys); err != nil {
		return exception.Wrap(exception.ErrStorageUnavailable, err)
	}
	if err := s.repo.CompleteDeletions(ctx, keys); err != nil {
		return err
	}
	domainlogger.FromContext(ctx).Info(ctx, "gallery objects cleaned up",
		domainlogger.String("event", "gallery.cleanup_completed"), domainlogger.Int("object_count", len(keys)))
	return nil
}
