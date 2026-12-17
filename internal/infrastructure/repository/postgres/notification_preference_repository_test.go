package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domain_repo "github.com/Doratou/Backend/internal/domain/repository/DB"
	"gorm.io/gorm"
)

func TestNotificationPreferenceRepository_ValidationGuards(t *testing.T) {
	ctx := context.Background()
	repo := NewNotificationPreferenceRepository(nil)

	if err := repo.Create(ctx, nil); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("Create(nil) = %v, want ErrBadRequest", err)
	}
	if err := repo.Create(ctx, &entity.UserNotificationPreference{
		UserID:   1,
		Platform: enum.NotificationPlatform("sms"),
		Event:    payload.NotificationEventPollCreated,
	}); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("Create(invalid platform) = %v, want ErrBadRequest", err)
	}

	if _, err := repo.FindByID(ctx, 0); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("FindByID(0) = %v, want ErrBadRequest", err)
	}
	if _, err := repo.FindByUserPlatformEvent(ctx, 0, enum.NotificationPlatformTelegram, payload.NotificationEventPollCreated); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("FindByUserPlatformEvent(0) = %v, want ErrBadRequest", err)
	}

	badPlatform := enum.NotificationPlatform("email")
	if _, err := repo.ListByUser(ctx, 1, &badPlatform); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("ListByUser(bad platform) = %v, want ErrBadRequest", err)
	}

	if _, err := repo.UpsertBatch(ctx, 1, nil); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("UpsertBatch(empty) = %v, want ErrBadRequest", err)
	}

	if err := repo.DeleteByUserPlatformEvent(ctx, 1, badPlatform, payload.NotificationEventPollCreated); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("DeleteByUserPlatformEvent(bad platform) = %v, want ErrBadRequest", err)
	}
	if err := repo.DeleteByUser(ctx, 1, &badPlatform); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("DeleteByUser(bad platform) = %v, want ErrBadRequest", err)
	}

	disabled, err := repo.FindDisabledUserIDs(ctx, []int64{0, -1}, enum.NotificationPlatformWebSocket, payload.NotificationEventPollCreated)
	if err != nil {
		t.Fatalf("FindDisabledUserIDs(no positive ids) unexpected error: %v", err)
	}
	if len(disabled) != 0 {
		t.Fatalf("expected empty disabled map, got %v", disabled)
	}

	if _, err := repo.FindDisabledUserIDs(ctx, []int64{1}, badPlatform, payload.NotificationEventPollCreated); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("FindDisabledUserIDs(bad platform) = %v, want ErrBadRequest", err)
	}
}

func TestNotificationPreferenceRepository_UniqueViolationHelper(t *testing.T) {
	if !isUniqueViolation(gorm.ErrDuplicatedKey) {
		t.Fatal("expected gorm.ErrDuplicatedKey to match")
	}
	if !isUniqueViolation(errors.New("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)")) {
		t.Fatal("expected SQLSTATE 23505 error to match")
	}
	if isUniqueViolation(errors.New("connection refused")) {
		t.Fatal("unexpected match for unrelated error")
	}
	var _ = domain_repo.NotificationPreferenceUpsert{}
}
