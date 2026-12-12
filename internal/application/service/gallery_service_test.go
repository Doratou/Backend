package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
)

func TestGalleryUploadRejectsFinancialBindingAndInvalidGroup(t *testing.T) {
	s := &attachmentService{}
	id := int64(1)
	for _, kind := range []enum.AttachmentType{enum.AttachmentTypeGalleryImage, enum.AttachmentTypeGalleryVideo} {
		if err := s.validateReceiptUpload(context.Background(), 1, kind, &id, nil); !errors.Is(err, exception.ErrBadRequest) {
			t.Fatalf("gallery upload accepted an expense binding: %v", err)
		}
		for _, groupID := range []*int64{nil, new(int64), galleryTestInt64(-1)} {
			if err := s.validateGroupContext(context.Background(), 1, groupID, kind); !errors.Is(err, exception.ErrBadRequest) {
				t.Fatalf("gallery upload accepted an invalid group: %v", err)
			}
		}
	}
}

func galleryTestInt64(v int64) *int64 { return &v }

func TestGalleryValidationAndPermissions(t *testing.T) {
	for _, title := range []string{"", "   ", strings.Repeat("آ", 201), "a\x00b", string([]byte{255})} {
		if _, err := galleryText(title, true, 200); err == nil {
			t.Fatalf("accepted invalid title %q", title)
		}
	}
	if title, err := galleryText("  سفر شمال  ", true, 200); err != nil || title != "سفر شمال" {
		t.Fatal(title, err)
	}
	for _, q := range []dto.GalleryListRequest{{Page: -1}, {Page: math.MaxInt, Limit: 100}, {Limit: 101}, {Kind: "IMAGE,VIDEO"}, {Sort: "id;drop"}, {Search: strings.Repeat("a", 101)}} {
		if _, err := galleryFilter(q); err == nil {
			t.Fatalf("accepted invalid filter %+v", q)
		}
	}
	f, err := galleryFilter(dto.GalleryListRequest{})
	if err != nil || f.Limit != 20 || f.Offset != 0 || f.Sort != "newest" {
		t.Fatal(f, err)
	}
	g := &entity.Group{CreatedByUserID: 1, Status: enum.GroupStatusActive}
	a := &entity.GalleryAlbum{CreatedByMemberID: 22}
	for _, tc := range []struct {
		m    entity.GroupMember
		want bool
	}{{entity.GroupMember{ID: 11, UserID: 1}, true}, {entity.GroupMember{ID: 22, UserID: 2}, true}, {entity.GroupMember{ID: 33, UserID: 3}, false}} {
		if galleryEditor(g, a, &tc.m) != tc.want {
			t.Fatal("wrong editor permission", tc)
		}
	}
	past := time.Now().Add(-time.Second)
	g.PremiumUntil = &past
	if g.IsActiveAt(time.Now()) {
		t.Fatal("expired premium writable")
	}
	limits := bootstrap.NewConstant()
	if limits.Attachment.MaxGalleryImageSize != 10<<20 || limits.Attachment.MaxGalleryVideoSize != 50<<20 {
		t.Fatal("wrong gallery limits")
	}
}
