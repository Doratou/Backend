package handler

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

const fastSettlerWindow = 24 * time.Hour

// BadgeHandler translates strongly-typed domain events into idempotent BadgeService progress calls.
type BadgeHandler struct {
	badgeSvc adapter.BadgeService
}

// NewBadgeHandler creates a BadgeHandler backed by badgeSvc.
func NewBadgeHandler(badgeSvc adapter.BadgeService) *BadgeHandler {
	return &BadgeHandler{badgeSvc: badgeSvc}
}

func (h *BadgeHandler) OnGroupClosed(ctx context.Context, ev event.GroupClosed) error {
	return h.badgeSvc.HandleGroupClosed(ctx, ev)
}

func (h *BadgeHandler) OnSettlementResponded(ctx context.Context, ev event.SettlementResponded) error {
	if ev.Status != enum.SettlementStatusSuccess || ev.ConfirmedAt == nil || ev.FromUserID <= 0 || ev.SettlementID <= 0 {
		return nil
	}
	diff := ev.ConfirmedAt.UTC().Sub(ev.CreatedAt.UTC())
	if diff < 0 || diff > fastSettlerWindow {
		return nil
	}
	return h.badgeSvc.RecordProgress(ctx, ev.FromUserID, enum.BadgeKeyFastSettler, enum.BadgeSourceTypeSettlement, ev.SettlementID)
}

func (h *BadgeHandler) OnExpenseCreated(ctx context.Context, ev event.ExpenseCreated) error {
	if ev.CreatorUserID <= 0 || ev.ExpenseID <= 0 {
		return nil
	}
	return h.badgeSvc.RecordProgress(ctx, ev.CreatorUserID, enum.BadgeKeyExpenseLogger, enum.BadgeSourceTypeExpense, ev.ExpenseID)
}

func (h *BadgeHandler) OnChecklistUpdated(ctx context.Context, ev event.ChecklistUpdated) error {
	if ev.Action != "claimed" || ev.ActorUserID <= 0 || ev.ItemID <= 0 {
		return nil
	}
	return h.badgeSvc.RecordProgress(ctx, ev.ActorUserID, enum.BadgeKeyChecklistHelper, enum.BadgeSourceTypeChecklistItem, ev.ItemID)
}

func (h *BadgeHandler) OnGalleryMediaAdded(ctx context.Context, ev event.GalleryMediaAdded) error {
	if ev.UploaderUserID <= 0 || len(ev.Items) == 0 {
		return nil
	}
	var errs []error
	for _, item := range ev.Items {
		if item.MediaID <= 0 || item.Kind != enum.GalleryMediaImage {
			continue
		}
		if err := h.badgeSvc.RecordProgress(ctx, ev.UploaderUserID, enum.BadgeKeyGalleryPhotographer, enum.BadgeSourceTypeGalleryMedia, item.MediaID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (h *BadgeHandler) OnPollCreated(ctx context.Context, ev event.PollCreated) error {
	if ev.CreatorUserID <= 0 || ev.PollID <= 0 {
		return nil
	}
	return h.badgeSvc.RecordProgress(ctx, ev.CreatorUserID, enum.BadgeKeyPollParticipant, enum.BadgeSourceTypePollVote, ev.PollID)
}

func (h *BadgeHandler) OnPollVoted(ctx context.Context, ev event.PollVoted) error {
	if ev.VoterUserID <= 0 || ev.PollID <= 0 {
		return nil
	}
	return h.badgeSvc.RecordProgress(ctx, ev.VoterUserID, enum.BadgeKeyPollParticipant, enum.BadgeSourceTypePollVote, ev.PollID)
}

func (h *BadgeHandler) OnFriendRequestResponded(ctx context.Context, ev event.FriendRequestResponded) error {
	if ev.Status != enum.FriendshipStatusAccepted || ev.RequestID <= 0 {
		return nil
	}
	var errs []error
	for _, uid := range []int64{ev.RequesterUserID, ev.ResponderUserID} {
		if uid <= 0 {
			continue
		}
		if err := h.badgeSvc.RecordProgress(ctx, uid, enum.BadgeKeySocialConnector, enum.BadgeSourceTypeFriendship, ev.RequestID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (h *BadgeHandler) OnLuckyDrawCompleted(ctx context.Context, ev event.LuckyDrawCompleted) error {
	if ev.DrawID <= 0 || ev.Winner.Type != enum.LuckyDrawCandidateTypeUser {
		return nil
	}
	var winnerUserID int64
	if err := json.Unmarshal(ev.Winner.Value, &winnerUserID); err != nil || winnerUserID <= 0 {
		return nil
	}
	return h.badgeSvc.RecordProgress(ctx, winnerUserID, enum.BadgeKeyLuckyWinner, enum.BadgeSourceTypeLuckyDraw, ev.DrawID)
}
