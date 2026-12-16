package handler

import (
	"context"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandler) OnPollCreated(ctx context.Context, ev event.PollCreated) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	creatorName := ev.CreatorName
	if creatorName == "" {
		creatorName, _ = h.resolver.resolveUserProfile(ctx, ev.CreatorUserID)
	}

	creatorID := ev.CreatorUserID
	return h.notifSvc.DispatchToGroup(ctx, ev.GroupID, &creatorID, nil, payload.NotificationEventPollCreated, payload.PollCreatedData{
		PollID:      ev.PollID,
		GroupID:     ev.GroupID,
		GroupName:   groupTitle,
		CreatorID:   strconv.FormatInt(ev.CreatorUserID, 10),
		CreatorName: creatorName,
		Question:    ev.Question,
		Options:     ev.Options,
		ExpiresAt:   ev.ExpiresAt,
	})
}

func (h *notificationHandler) OnPollClosed(ctx context.Context, ev event.PollClosed) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}

	results := make([]payload.PollOptionResult, len(ev.Results))
	for i, r := range ev.Results {
		results[i] = payload.PollOptionResult{
			OptionID:   r.OptionID,
			Text:       r.Text,
			VoteCount:  r.VoteCount,
			Percentage: r.Percentage,
		}
	}
	winners := make([]payload.PollOptionResult, len(ev.WinningOptions))
	for i, w := range ev.WinningOptions {
		winners[i] = payload.PollOptionResult{
			OptionID:   w.OptionID,
			Text:       w.Text,
			VoteCount:  w.VoteCount,
			Percentage: w.Percentage,
		}
	}

	closedBy := ev.ClosedByUserID
	return h.notifSvc.DispatchToGroup(ctx, ev.GroupID, &closedBy, nil, payload.NotificationEventPollClosed, payload.PollClosedData{
		PollID:         ev.PollID,
		GroupID:        ev.GroupID,
		GroupName:      groupTitle,
		Question:       ev.Question,
		TotalVotes:     ev.TotalVotes,
		Results:        results,
		WinningOptions: winners,
		ClosedAt:       ev.OccurredAt(),
	})
}

func (h *notificationHandler) OnLuckyDrawCreated(ctx context.Context, ev event.LuckyDrawCreated) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	creatorName := ev.CreatorName
	if creatorName == "" {
		creatorName, _ = h.resolver.resolveUserProfile(ctx, ev.CreatorUserID)
	}

	candidates := make([]string, 0, len(ev.Candidates))
	for _, c := range ev.Candidates {
		_, displayName := h.resolver.resolveLuckyDrawCandidate(ctx, c)
		candidates = append(candidates, displayName)
	}

	creatorID := ev.CreatorUserID
	return h.notifSvc.DispatchToGroup(ctx, ev.GroupID, &creatorID, nil, payload.NotificationEventDrawCreated, payload.DrawCreatedData{
		DrawID:      ev.DrawID,
		GroupID:     ev.GroupID,
		GroupName:   groupTitle,
		CreatorID:   strconv.FormatInt(ev.CreatorUserID, 10),
		CreatorName: creatorName,
		Title:       ev.Title,
		Candidates:  candidates,
		CreatedAt:   ev.OccurredAt(),
	})
}

func (h *notificationHandler) OnLuckyDrawCompleted(ctx context.Context, ev event.LuckyDrawCompleted) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	winnerID, winnerName := h.resolver.resolveLuckyDrawCandidate(ctx, ev.Winner)

	actorID := ev.ActorUserID
	return h.notifSvc.DispatchToGroup(ctx, ev.GroupID, &actorID, nil, payload.NotificationEventDrawResult, payload.DrawResultData{
		DrawID:     ev.DrawID,
		GroupID:    ev.GroupID,
		GroupName:  groupTitle,
		Title:      ev.Title,
		WinnerID:   winnerID,
		WinnerName: winnerName,
		DrawnAt:    ev.OccurredAt(),
	})
}

func (h *notificationHandler) OnChecklistUpdated(ctx context.Context, ev event.ChecklistUpdated) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolver.resolveGroupTitle(ctx, ev.GroupID)
	}
	actorName := ev.ActorName
	if actorName == "" {
		actorName, _ = h.resolver.resolveUserProfile(ctx, ev.ActorUserID)
	}

	actorID := ev.ActorUserID
	return h.notifSvc.DispatchToGroup(ctx, ev.GroupID, &actorID, nil, payload.NotificationEventChecklistUpdated, payload.ChecklistUpdatedData{
		GroupID:       ev.GroupID,
		GroupName:     groupTitle,
		UpdatedByID:   strconv.FormatInt(ev.ActorUserID, 10),
		UpdatedByName: actorName,
		UpdatedAt:     ev.OccurredAt(),
	})
}
