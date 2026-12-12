package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	storage "github.com/Doratou/Backend/internal/domain/repository/storage"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	mediaInfra "github.com/Doratou/Backend/internal/infrastructure/media"
	pg "github.com/Doratou/Backend/internal/infrastructure/repository/postgres"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type galleryTestStorage struct {
	storage.StorageRepository
	mu         sync.Mutex
	data       map[string][]byte
	failDelete bool
}

func (f *galleryTestStorage) DownloadFile(_ context.Context, key string) (io.ReadCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.data[key]
	if !ok {
		return nil, errors.New("missing object")
	}
	return io.NopCloser(bytes.NewReader(v)), nil
}

func (f *galleryTestStorage) UploadFile(_ context.Context, key string, r io.Reader, size int64, _ string) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil || int64(len(data)) != size {
		return "", errors.New("size mismatch")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[key] = data
	return key, nil
}

func (f *galleryTestStorage) DeleteFilesBatch(_ context.Context, keys []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failDelete {
		return errors.New("storage offline")
	}
	for _, key := range keys {
		delete(f.data, key)
	}
	return nil
}

func (f *galleryTestStorage) GetPresignedURLsBatch(_ context.Context, keys []string, _ time.Duration) (map[string]string, error) {
	out := map[string]string{}
	for _, key := range keys {
		out[key] = "https://gallery.invalid/" + key + "?signed=test"
	}
	return out, nil
}

func galleryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	raw := os.Getenv("DORATOU_GALLERY_TEST_ADMIN_URL")
	if raw == "" {
		t.Skip("set DORATOU_GALLERY_TEST_ADMIN_URL to a local PostgreSQL admin URL; a disposable database is created")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" || u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" {
		t.Fatal("integration tests require an explicitly configured localhost PostgreSQL URL")
	}
	admin, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("doratou_gallery_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.ExecContext(context.Background(), "CREATE DATABASE "+quoted); err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := gorm.Open(postgres.Open(u.String()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(10)
	t.Cleanup(func() {
		_ = sqlDB.Close()
		if !strings.HasPrefix(name, "doratou_gallery_test_") {
			t.Error("unsafe test database name")
			return
		}
		if _, e := admin.ExecContext(context.Background(), "DROP DATABASE "+quoted+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	})
	if err = goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err = goose.Up(sqlDB, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	return db
}

func expectGalleryCode(t *testing.T, err error, want string) {
	t.Helper()
	var app *exception.AppError
	if !errors.As(err, &app) || app.Code != want {
		t.Fatalf("want %s, got %v", want, err)
	}
}

func TestGalleryIntegration(t *testing.T) {
	db := galleryTestDB(t)
	ctx := context.Background()
	databaseAdapter := &database.PostgresDatabase{DB: db}
	r := pg.NewGalleryRepository(databaseAdapter)
	plans := pg.NewGroupPlanRepository(databaseAdapter)
	files := &galleryTestStorage{data: map[string][]byte{}}
	limits := bootstrap.NewConstant()
	svc := NewGalleryService(r, plans, database.NewTrxManager(databaseAdapter), database.NewReadSnapshotTrxManager(databaseAdapter), files, nil, mediaInfra.NewGalleryInspector(), limits)
	users := make([]entity.User, 4)
	for i := range users {
		email := fmt.Sprintf("gallery-%d@example.invalid", i)
		hash := "not-used-by-this-test"
		users[i] = entity.User{Name: fmt.Sprintf("Gallery fixture %d", i), Email: &email, PasswordHash: &hash, Status: enum.UserStatusActive}
		if err := db.Omit("UploadedAttachments").Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	group := entity.Group{Title: "Gallery test", CreatedByUserID: users[0].ID, Status: enum.GroupStatusActive}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	members := make([]entity.GroupMember, 3)
	for i := range members {
		members[i] = entity.GroupMember{GroupID: group.ID, UserID: users[i].ID, Status: enum.GroupMemberStatusActive}
		if err := db.Create(&members[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	var imageData bytes.Buffer
	_ = png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 800, 400)))
	upload := func(userID, groupID int64, data []byte, mime string) *entity.Attachment {
		t.Helper()
		key := fmt.Sprintf("attachments/gallery_fixture/%d/%d", userID, time.Now().UnixNano())
		size := int64(len(data))
		name := "photo.png"
		kind := enum.AttachmentTypeGalleryImage
		if mime == "video/mp4" {
			kind = enum.AttachmentTypeGalleryVideo
			name = "video.mp4"
		}
		a := &entity.Attachment{GroupID: &groupID, UploadedByUserID: &userID, Type: kind, ObjectKey: &key, MimeType: &mime, FileSizeBytes: &size, OriginalFilename: &name}
		if err := db.Create(a).Error; err != nil {
			t.Fatal(err)
		}
		files.mu.Lock()
		files.data[key] = append([]byte(nil), data...)
		files.mu.Unlock()
		return a
	}
	createAlbum := func(userID int64, title string) *dto.GalleryAlbumResponse {
		t.Helper()
		a, e := svc.CreateAlbum(ctx, userID, group.ID, dto.CreateGalleryAlbumRequest{Title: title})
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	album := createAlbum(users[1].ID, "سفر شمال")
	t.Run("non-member denied", func(t *testing.T) {
		_, e := svc.ListAlbums(ctx, users[3].ID, group.ID, dto.GalleryListRequest{})
		expectGalleryCode(t, e, "GALLERY_FORBIDDEN")
	})
	original := upload(users[2].ID, group.ID, imageData.Bytes(), "image/png")
	var first *dto.GalleryMediaResponse
	var publishedVideo *entity.Attachment
	t.Run("member adds to another album and gets preview", func(t *testing.T) {
		out, e := svc.AddMedia(ctx, users[2].ID, group.ID, album.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: original.ID, Title: "کنار دریا"}}})
		if e != nil {
			t.Fatal(e)
		}
		if len(out.Items) != 1 || out.Items[0].PreviewURL == nil || out.Items[0].CanDelete || out.Album.MediaCount != 1 {
			t.Fatalf("wrong response %+v", out)
		}
		first = &out.Items[0]
		if first.Width == nil || *first.Width != 800 {
			t.Fatal("dimensions missing")
		}
		usage, e := plans.Usage(ctx, group.ID)
		if e != nil || usage.StorageUsedBytes <= *original.FileSizeBytes {
			t.Fatal("preview is not charged to quota", usage, e)
		}
	})
	t.Run("uploader cannot change or delete published content", func(t *testing.T) {
		e := svc.DeleteMedia(ctx, users[2].ID, group.ID, album.ID, first.ID)
		expectGalleryCode(t, e, "GALLERY_EDITOR_REQUIRED")
		rotation := 90
		_, e = svc.UpdateMedia(ctx, users[2].ID, group.ID, album.ID, first.ID, dto.UpdateGalleryMediaRequest{Rotation: &rotation})
		expectGalleryCode(t, e, "GALLERY_EDITOR_REQUIRED")
	})
	policy := NewGalleryAttachmentPolicy(r)
	t.Run("generic attachment endpoint cannot bypass gallery deletion", func(t *testing.T) {
		err := database.NewTrxManager(databaseAdapter).WithTransaction(ctx, func(tx context.Context) error { return policy.Delete(tx, original, users[2].ID) })
		expectGalleryCode(t, err, "GALLERY_USE_MEDIA_ENDPOINT")
	})
	t.Run("owner may persist rotation", func(t *testing.T) {
		angle := 90
		out, e := svc.UpdateMedia(ctx, users[0].ID, group.ID, album.ID, first.ID, dto.UpdateGalleryMediaRequest{Rotation: &angle})
		if e != nil || out.Rotation != 90 || !out.CanDelete {
			t.Fatal(out, e)
		}
	})
	t.Run("duplicate publication rejected", func(t *testing.T) {
		_, e := svc.AddMedia(ctx, users[2].ID, group.ID, album.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: original.ID, Title: "تکراری"}}})
		expectGalleryCode(t, e, "GALLERY_ATTACHMENT_ALREADY_USED")
	})
	t.Run("batch is atomic and failed previews cleaned", func(t *testing.T) {
		valid := upload(users[2].ID, group.ID, imageData.Bytes(), "image/png")
		broken := upload(users[2].ID, group.ID, []byte("not an image"), "image/png")
		before, e := plans.Usage(ctx, group.ID)
		if e != nil {
			t.Fatal(e)
		}
		_, e = svc.AddMedia(ctx, users[2].ID, group.ID, album.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: valid.ID, Title: "درست"}, {AttachmentID: broken.ID, Title: "خراب"}}})
		expectGalleryCode(t, e, "GALLERY_INVALID_MEDIA")
		after, _ := plans.Usage(ctx, group.ID)
		if after.StorageUsedBytes != before.StorageUsedBytes {
			t.Fatal("failed batch leaked preview quota")
		}
		bound, _ := r.FindMediaByAttachment(ctx, valid.ID)
		if bound != nil {
			t.Fatal("batch partially committed")
		}
	})
	t.Run("cannot publish another member file", func(t *testing.T) {
		a := upload(users[1].ID, group.ID, imageData.Bytes(), "image/png")
		_, e := svc.AddMedia(ctx, users[2].ID, group.ID, album.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: a.ID, Title: "اشتباه"}}})
		expectGalleryCode(t, e, "GALLERY_INVALID_ATTACHMENT")
	})
	t.Run("cover selection, filtering and safe search", func(t *testing.T) {
		cover := first.ID
		out, e := svc.UpdateAlbum(ctx, users[1].ID, group.ID, album.ID, dto.UpdateGalleryAlbumRequest{CoverMediaID: &cover})
		if e != nil || out.CoverMediaID == nil || out.CoverURL == nil {
			t.Fatal(out, e)
		}
		list, e := svc.ListAlbums(ctx, users[0].ID, group.ID, dto.GalleryListRequest{Search: "شمال"})
		if e != nil || list.Pagination.Total != 1 || list.Summary.ImageCount != 1 {
			t.Fatal(list, e)
		}
		list, e = svc.ListAlbums(ctx, users[0].ID, group.ID, dto.GalleryListRequest{Search: "%"})
		if e != nil || list.Pagination.Total != 0 {
			t.Fatal("wildcard not escaped", list, e)
		}
		empty, e := svc.ListMedia(ctx, users[0].ID, group.ID, album.ID, dto.GalleryListRequest{Kind: enum.GalleryMediaVideo})
		if e != nil || len(empty.Items) != 0 || empty.Pagination.Total != 0 || empty.Album.ImageCount != 1 {
			t.Fatal(empty, e)
		}
	})
	t.Run("concurrent publication creates exactly one item", func(t *testing.T) {
		a := upload(users[2].ID, group.ID, imageData.Bytes(), "image/png")
		target := createAlbum(users[1].ID, "دوم")
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, e := svc.AddMedia(ctx, users[2].ID, group.ID, target.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: a.ID, Title: "همزمان"}}})
				results <- e
			}()
		}
		wg.Wait()
		close(results)
		successes, conflicts := 0, 0
		for e := range results {
			if e == nil {
				successes++
			} else {
				var app *exception.AppError
				if errors.As(e, &app) && app.Code == "GALLERY_ATTACHMENT_ALREADY_USED" {
					conflicts++
				} else {
					t.Fatal(e)
				}
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatal(successes, conflicts)
		}
	})
	t.Run("MP4 metadata and fifty MiB limit", func(t *testing.T) {
		box := func(k string, d []byte) []byte {
			b := make([]byte, len(d)+8)
			binary.BigEndian.PutUint32(b, uint32(len(b)))
			copy(b[4:8], k)
			copy(b[8:], d)
			return b
		}
		tk := make([]byte, 84)
		binary.BigEndian.PutUint32(tk[76:80], 640<<16)
		binary.BigEndian.PutUint32(tk[80:84], 360<<16)
		md := make([]byte, 24)
		binary.BigEndian.PutUint32(md[12:16], 1000)
		binary.BigEndian.PutUint32(md[16:20], 3000)
		hd := make([]byte, 12)
		copy(hd[8:], "vide")
		track := box("trak", append(box("tkhd", tk), box("mdia", append(box("mdhd", md), box("hdlr", hd)...))...))
		data := append(box("ftyp", []byte("isom0000isom")), box("mdat", []byte{1})...)
		data = append(data, box("moov", track)...)
		a := upload(users[2].ID, group.ID, data, "video/mp4")
		publishedVideo = a
		poster := upload(users[2].ID, group.ID, imageData.Bytes(), "image/png")
		out, e := svc.AddMedia(ctx, users[2].ID, group.ID, album.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: a.ID, PreviewAttachmentID: &poster.ID, Title: "فیلم ساحل"}}})
		if e != nil || out.Items[0].Kind != enum.GalleryMediaVideo || *out.Items[0].DurationMS != 3000 {
			t.Fatal(out, e)
		}
		if out.Items[0].PreviewURL == nil {
			t.Fatal("video poster missing")
		}
		detail, e := svc.GetMedia(ctx, users[0].ID, group.ID, album.ID, out.Items[0].ID)
		if e != nil || detail.Navigation == nil || detail.Navigation.Position != 1 || detail.Navigation.Total != 2 || detail.Navigation.NextMediaID == nil || *detail.Navigation.NextMediaID != first.ID {
			t.Fatal("wrong lightbox navigation", detail, e)
		}
		validator := &attachmentService{consts: limits}
		expectGalleryCode(t, validator.validateFile(enum.AttachmentTypeGalleryVideo, 50<<20+1, "video/mp4"), "FILE_TOO_LARGE")
	})
	t.Run("album creator deletes and cleanup retries storage outage", func(t *testing.T) {
		files.failDelete = true
		before, _ := plans.Usage(ctx, group.ID)
		if e := svc.DeleteMedia(ctx, users[1].ID, group.ID, album.ID, first.ID); e != nil {
			t.Fatal(e)
		}
		after, _ := plans.Usage(ctx, group.ID)
		if after.StorageUsedBytes >= before.StorageUsedBytes {
			t.Fatal("quota was not freed")
		}
		if e := svc.Cleanup(ctx); e == nil {
			t.Fatal("expected storage outage")
		}
		pending, e := r.PendingDeletions(ctx, 100)
		if e != nil || len(pending) < 2 {
			t.Fatal(pending, e)
		}
		files.failDelete = false
		if e = svc.Cleanup(ctx); e != nil {
			t.Fatal(e)
		}
		pending, e = r.PendingDeletions(ctx, 100)
		if e != nil || len(pending) != 0 {
			t.Fatal(pending, e)
		}
		fresh, e := svc.GetAlbum(ctx, users[1].ID, group.ID, album.ID)
		if e != nil || fresh.ImageCount != 0 {
			t.Fatal(fresh, e)
		}
	})
	t.Run("album deletion removes all its media", func(t *testing.T) {
		a := createAlbum(users[1].ID, "حذف کامل")
		file := upload(users[2].ID, group.ID, imageData.Bytes(), "image/png")
		if _, e := svc.AddMedia(ctx, users[2].ID, group.ID, a.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: file.ID, Title: "عکس"}}}); e != nil {
			t.Fatal(e)
		}
		expectGalleryCode(t, svc.DeleteAlbum(ctx, users[2].ID, group.ID, a.ID), "GALLERY_EDITOR_REQUIRED")
		if e := svc.DeleteAlbum(ctx, users[1].ID, group.ID, a.ID); e != nil {
			t.Fatal(e)
		}
		_, e := svc.GetAlbum(ctx, users[0].ID, group.ID, a.ID)
		expectGalleryCode(t, e, "GALLERY_ALBUM_NOT_FOUND")
		var count int64
		db.Model(&entity.Attachment{}).Where("id=?", file.ID).Count(&count)
		if count != 0 {
			t.Fatal("album left its original attachment alive")
		}
	})
	t.Run("group scoping and quota include generated previews", func(t *testing.T) {
		other := entity.Group{Title: "Other gallery", CreatedByUserID: users[0].ID, Status: enum.GroupStatusActive}
		if e := db.Create(&other).Error; e != nil {
			t.Fatal(e)
		}
		for i := 0; i < 3; i++ {
			if e := db.Create(&entity.GroupMember{GroupID: other.ID, UserID: users[i].ID, Status: enum.GroupMemberStatusActive}).Error; e != nil {
				t.Fatal(e)
			}
		}
		wrong := upload(users[2].ID, other.ID, imageData.Bytes(), "image/png")
		_, e := svc.AddMedia(ctx, users[2].ID, group.ID, album.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: wrong.ID, Title: "گروه دیگر"}}})
		expectGalleryCode(t, e, "GALLERY_INVALID_ATTACHMENT")
		_, e = svc.GetAlbum(ctx, users[0].ID, other.ID, album.ID)
		expectGalleryCode(t, e, "GALLERY_ALBUM_NOT_FOUND")
		for i, size := range []int64{50 << 20, (50 << 20) - *wrong.FileSizeBytes} {
			key := fmt.Sprintf("quota-fixture-%d", i)
			mime := "video/mp4"
			a := entity.Attachment{GroupID: &other.ID, UploadedByUserID: &users[0].ID, Type: enum.AttachmentTypeGalleryVideo, ObjectKey: &key, MimeType: &mime, FileSizeBytes: &size}
			if e = db.Create(&a).Error; e != nil {
				t.Fatal(e)
			}
		}
		otherAlbum, e := svc.CreateAlbum(ctx, users[1].ID, other.ID, dto.CreateGalleryAlbumRequest{Title: "ظرفیت"})
		if e != nil {
			t.Fatal(e)
		}
		_, e = svc.AddMedia(ctx, users[2].ID, other.ID, otherAlbum.ID, dto.AddGalleryMediaRequest{Items: []dto.GalleryMediaInput{{AttachmentID: wrong.ID, Title: "بیش از ظرفیت"}}})
		expectGalleryCode(t, e, "GROUP_STORAGE_CAPACITY")
		bound, e := r.FindMediaByAttachment(ctx, wrong.ID)
		if e != nil || bound != nil {
			t.Fatal("quota failure partially published media", bound, e)
		}
	})
	t.Run("former member loses every access path", func(t *testing.T) {
		if err := db.Model(&entity.GroupMember{}).Where("id=?", members[2].ID).Updates(map[string]any{"status": "INACTIVE", "left_at": time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		_, e := svc.GetAlbum(ctx, users[2].ID, group.ID, album.ID)
		expectGalleryCode(t, e, "GALLERY_FORBIDDEN")
		expectGalleryCode(t, policy.Read(ctx, publishedVideo, users[2].ID), "GALLERY_FORBIDDEN")
		urls, e := pg.NewAttachmentRepository(databaseAdapter).FindAccessibleByIDs(ctx, users[2].ID, []int64{publishedVideo.ID})
		if e != nil || len(urls) != 0 {
			t.Fatal("batch URLs leaked", urls, e)
		}
		list, e := svc.ListMedia(ctx, users[0].ID, group.ID, album.ID, dto.GalleryListRequest{Kind: enum.GalleryMediaVideo})
		if e != nil || len(list.Items) != 1 || !list.Items[0].CreatedBy.IsFormerMember {
			t.Fatal("former author metadata missing", list, e)
		}
	})
	t.Run("settlement and archive freeze writes but preserve reads", func(t *testing.T) {
		for _, status := range []string{"SETTLING", "CLOSED"} {
			if err := db.Model(&entity.Group{}).Where("id=?", group.ID).Update("status", status).Error; err != nil {
				t.Fatal(err)
			}
			out, e := svc.ListAlbums(ctx, users[0].ID, group.ID, dto.GalleryListRequest{})
			if e != nil || !out.IsFrozen || out.CanCreateAlbum {
				t.Fatal(out, e)
			}
			if e = policy.Read(ctx, publishedVideo, users[0].ID); e != nil {
				t.Fatal("archived media no longer readable", e)
			}
			_, e = svc.CreateAlbum(ctx, users[0].ID, group.ID, dto.CreateGalleryAlbumRequest{Title: "ممنوع"})
			expectGalleryCode(t, e, "GALLERY_FROZEN")
			e = svc.DeleteAlbum(ctx, users[0].ID, group.ID, album.ID)
			expectGalleryCode(t, e, "GALLERY_FROZEN")
		}
	})
	t.Run("migration rollback and reapply", func(t *testing.T) {
		sqlDB, _ := db.DB()
		dir := filepath.Join("..", "..", "..", "migrations")
		if e := goose.Down(sqlDB, dir); e != nil {
			t.Fatal(e)
		}
		if e := goose.Up(sqlDB, dir); e != nil {
			t.Fatal(e)
		}
	})
}
