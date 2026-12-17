package redis

import (
	"context"
	"testing"
	"time"
)

func TestTelegramDeliveryRepository_InputGuards(t *testing.T) {
	repo := NewTelegramDeliveryRepository(nil)
	ctx := context.Background()

	// Empty messageID or invalid userID must fail open on acquire and no-op on mark/release.
	acquired, err := repo.TryAcquireDelivery(ctx, "", 10, time.Minute)
	if err != nil || !acquired {
		t.Fatalf("TryAcquireDelivery with empty messageID = (%v, %v), want (true, nil)", acquired, err)
	}
	acquired, err = repo.TryAcquireDelivery(ctx, "msg-1", 0, time.Minute)
	if err != nil || !acquired {
		t.Fatalf("TryAcquireDelivery with invalid userID = (%v, %v), want (true, nil)", acquired, err)
	}
	if err := repo.MarkDelivered(ctx, "", 10, time.Minute); err != nil {
		t.Fatalf("MarkDelivered empty messageID unexpected error: %v", err)
	}
	if err := repo.ReleaseDelivery(ctx, "", 10); err != nil {
		t.Fatalf("ReleaseDelivery empty messageID unexpected error: %v", err)
	}
	if err := repo.ReleaseDelivery(ctx, "msg-1", 0); err != nil {
		t.Fatalf("ReleaseDelivery invalid userID unexpected error: %v", err)
	}
}
