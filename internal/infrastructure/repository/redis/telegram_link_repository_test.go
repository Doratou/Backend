package redis

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/domain/exception"
)

func TestTelegramLinkRepository_ValidationGuards(t *testing.T) {
	ctx := context.Background()
	repo := NewTelegramLinkRepository(nil)

	if err := repo.SaveLinkCode(ctx, 0, "ABCD1234", time.Minute); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("SaveLinkCode(user=0) = %v, want ErrBadRequest", err)
	}
	if err := repo.SaveLinkCode(ctx, 1, "   ", time.Minute); !errors.Is(err, exception.ErrBadRequest) {
		t.Fatalf("SaveLinkCode(empty code) = %v, want ErrBadRequest", err)
	}
	if _, err := repo.ConsumeLinkCode(ctx, "   "); !errors.Is(err, exception.ErrTelegramLinkCodeInvalid) {
		t.Fatalf("ConsumeLinkCode(empty) = %v, want ErrTelegramLinkCodeInvalid", err)
	}
}
