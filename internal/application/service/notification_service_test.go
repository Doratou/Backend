package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type stubNotifRepo struct {
	domain_repo.NotificationRepository
	batched []*entity.Notification
}

func (r *stubNotifRepo) CreateBatch(_ context.Context, notifications []*entity.Notification) error {
	r.batched = append(r.batched, notifications...)
	return nil
}

type stubAnnouncementGroupRepo struct {
	domain_repo.GroupRepository
	group   *entity.Group
	members []entity.GroupMember
}

func (r *stubAnnouncementGroupRepo) FindByID(_ context.Context, _ int64) (*entity.Group, int64, error) {
	return r.group, int64(len(r.members)), nil
}

func (r *stubAnnouncementGroupRepo) ListActiveMembers(_ context.Context, _ int64) ([]entity.GroupMember, error) {
	return r.members, nil
}

type stubAnnouncementEventPub struct {
	registered []event.Event
	published  []event.Event
	err        error
}

func (s *stubAnnouncementEventPub) Register(events ...event.Event) {
	s.registered = append(s.registered, events...)
}

func (s *stubAnnouncementEventPub) Publish(_ context.Context, events ...event.Event) error {
	s.published = append(s.published, events...)
	return s.err
}

func TestNotificationService_CreateGroupAnnouncementPublishesDomainEvent(t *testing.T) {
	ctx := context.Background()
	groupRepo := &stubAnnouncementGroupRepo{
		group: &entity.Group{
			BaseEntity:      entity.BaseEntity{ID: 77},
			Title:           "Ramsar Trip",
			CreatedByUserID: 1,
			Status:          enum.GroupStatusActive,
		},
		members: []entity.GroupMember{
			{UserID: 1},
			{UserID: 2},
			{UserID: 3},
		},
	}

	notifRepo := &stubNotifRepo{}
	evPub := &stubAnnouncementEventPub{}
	svc := NewNotificationService(notifRepo, groupRepo, nil, nil, NotificationServiceConfig{
		EventPublisher: evPub,
	})

	if len(evPub.registered) != 1 || evPub.registered[0].EventType() != (event.GroupAnnouncementCreated{}).EventType() {
		t.Fatalf("expected GroupAnnouncementCreated registered on startup, got %+v", evPub.registered)
	}

	resp, err := svc.CreateGroupAnnouncement(ctx, 1, 77, dto.GroupAnnouncementRequest{
		Title:   "Gather",
		Message: "Meet at 9am",
	})
	if err != nil {
		t.Fatalf("CreateGroupAnnouncement() unexpected error: %v", err)
	}
	if resp.DispatchedCount != 2 {
		t.Fatalf("expected 2 non-owner recipients, got %d", resp.DispatchedCount)
	}
	if len(evPub.published) != 1 {
		t.Fatalf("expected 1 published GroupAnnouncementCreated event, got %d", len(evPub.published))
	}

	ev, ok := evPub.published[0].(event.GroupAnnouncementCreated)
	if !ok {
		t.Fatalf("expected GroupAnnouncementCreated event, got %T", evPub.published[0])
	}
	if ev.GroupID != 77 || ev.GroupTitle != "Ramsar Trip" || ev.OwnerUserID != 1 || !reflect.DeepEqual(ev.RecipientUserIDs, []int64{2, 3}) || ev.Title != "Gather" || ev.Message != "Meet at 9am" {
		t.Fatalf("unexpected GroupAnnouncementCreated payload: %+v", ev)
	}

	// EventBus error must not fail the HTTP announcement operation after DB write.
	evPub.err = errors.New("event bus error")
	if _, err := svc.CreateGroupAnnouncement(ctx, 1, 77, dto.GroupAnnouncementRequest{
		Title:   "Reminder",
		Message: "Don't be late",
	}); err != nil {
		t.Fatalf("expected announcement to succeed when EventBus publish fails, got %v", err)
	}
}
