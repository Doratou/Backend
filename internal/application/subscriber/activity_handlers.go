package subscriber

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
)

func (h *notificationHandlers) onPollCreated(ctx context.Context, ev event.PollCreated) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
	}
	creatorName := ev.CreatorName
	if creatorName == "" {
		creatorName, _ = h.resolveUserProfile(ctx, ev.CreatorUserID)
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

func (h *notificationHandlers) onPollClosed(ctx context.Context, ev event.PollClosed) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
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

func (h *notificationHandlers) onLuckyDrawCreated(ctx context.Context, ev event.LuckyDrawCreated) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
	}
	creatorName := ev.CreatorName
	if creatorName == "" {
		creatorName, _ = h.resolveUserProfile(ctx, ev.CreatorUserID)
	}

	candidates := make([]string, 0, len(ev.Candidates))
	for _, c := range ev.Candidates {
		_, displayName := h.resolveLuckyDrawCandidate(ctx, c)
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

func (h *notificationHandlers) onLuckyDrawCompleted(ctx context.Context, ev event.LuckyDrawCompleted) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
	}
	winnerID, winnerName := h.resolveLuckyDrawCandidate(ctx, ev.Winner)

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

func (h *notificationHandlers) resolveLuckyDrawCandidate(ctx context.Context, c event.LuckyDrawCandidateSnapshot) (string, string) {
	switch c.Type {
	case enum.LuckyDrawCandidateTypeUser:
		var uid int64
		if err := json.Unmarshal(c.Value, &uid); err == nil && uid > 0 {
			uidStr := strconv.FormatInt(uid, 10)
			name, _ := h.resolveUserProfile(ctx, uid)
			if name == "" {
				name = uidStr
			}
			return uidStr, name
		}
	case enum.LuckyDrawCandidateTypeText:
		var title string
		if err := json.Unmarshal(c.Value, &title); err == nil {
			return "", title
		}
	}
	return "", string(c.Value)
}

func (h *notificationHandlers) onChecklistUpdated(ctx context.Context, ev event.ChecklistUpdated) error {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = h.resolveGroupTitle(ctx, ev.GroupID)
	}
	actorName := ev.ActorName
	if actorName == "" {
		actorName, _ = h.resolveUserProfile(ctx, ev.ActorUserID)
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
