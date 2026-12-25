package handler

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type targetResolver struct {
	groupRepo domain_db.GroupRepository
	userRepo  domain_db.UserRepository
}

func (r targetResolver) resolveGroupAnnouncementData(ctx context.Context, ev event.GroupAnnouncementCreated) payload.GroupAnnouncementData {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = r.resolveGroupTitle(ctx, ev.GroupID)
	}
	senderName := ev.OwnerName
	if senderName == "" {
		senderName, _ = r.resolveUserProfile(ctx, ev.OwnerUserID)
	}
	if senderName == "" {
		senderName = "Group Owner"
	}

	return payload.GroupAnnouncementData{
		GroupID:    ev.GroupID,
		GroupName:  groupTitle,
		SenderID:   strconv.FormatInt(ev.OwnerUserID, 10),
		SenderName: senderName,
		Title:      ev.Title,
		Message:    ev.Message,
		SentAt:     ev.OccurredAt(),
	}
}

func (r targetResolver) resolveGroupInviteReceivedData(ctx context.Context, ev event.GroupInviteSent) payload.GroupInviteReceivedData {
	groupTitle := ev.GroupTitle
	if groupTitle == "" {
		groupTitle = r.resolveGroupTitle(ctx, ev.GroupID)
	}
	senderName, senderAvatarID := r.resolveUserProfile(ctx, ev.SenderUserID)

	return payload.GroupInviteReceivedData{
		InviteID:       ev.InviteID,
		GroupID:        ev.GroupID,
		GroupName:      groupTitle,
		SenderID:       strconv.FormatInt(ev.SenderUserID, 10),
		SenderName:     senderName,
		SenderAvatarID: senderAvatarID,
		InvitedAt:      ev.OccurredAt(),
	}
}

func (r targetResolver) resolveGroupTitle(ctx context.Context, groupID int64) string {
	if r.groupRepo == nil || groupID <= 0 {
		return ""
	}
	group, _, err := r.groupRepo.FindByID(ctx, groupID)
	if err != nil || group == nil {
		return ""
	}
	return group.Title
}

func (r targetResolver) resolveUserProfile(ctx context.Context, userID int64) (string, int64) {
	if r.userRepo == nil || userID <= 0 {
		return "", 0
	}
	user, err := r.userRepo.FindByID(ctx, userID)
	if err != nil || user == nil {
		return "", 0
	}
	var avatarID int64
	if user.AvatarAttachmentID != nil {
		avatarID = *user.AvatarAttachmentID
	}
	return user.Name, avatarID
}

func (r targetResolver) resolveLuckyDrawCandidate(ctx context.Context, c event.LuckyDrawCandidateSnapshot) (string, string) {
	switch c.Type {
	case enum.LuckyDrawCandidateTypeUser:
		var uid int64
		if err := json.Unmarshal(c.Value, &uid); err == nil && uid > 0 {
			uidStr := strconv.FormatInt(uid, 10)
			name, _ := r.resolveUserProfile(ctx, uid)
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
