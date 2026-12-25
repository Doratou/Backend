package service

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

func effectiveCardVisibility(v enum.CardVisibility) enum.CardVisibility {
	if v == "" {
		return enum.CardVisibilityPrivate
	}
	return v
}

func visibleCardForUser(viewerUserID int64, user *entity.User, isFriend bool) *string {
	if user == nil || user.CardNumber == nil || *user.CardNumber == "" {
		return nil
	}
	if user.ID == viewerUserID {
		cardNum := *user.CardNumber
		return &cardNum
	}
	if user.Status != enum.UserStatusActive {
		return nil
	}
	switch effectiveCardVisibility(user.CardVisibility) {
	case enum.CardVisibilityPublic:
		cardNum := *user.CardNumber
		return &cardNum
	case enum.CardVisibilityPrivate:
		if !isFriend {
			return nil
		}
		cardNum := *user.CardNumber
		return &cardNum
	default:
		return nil
	}
}

func resolveVisibleCardNumbers(
	ctx context.Context,
	viewerUserID int64,
	users []*entity.User,
	friends domainDB.FriendshipRepository,
) (map[int64]*string, error) {
	if groupadmin.Group(ctx, viewerUserID, groupadmin.Read) > 0 {
		return nil, nil
	}
	result := make(map[int64]*string, len(users))
	privateTargetIDs := make([]int64, 0, len(users))
	seenPrivate := make(map[int64]bool)

	for _, u := range users {
		if u == nil || u.CardNumber == nil || *u.CardNumber == "" {
			continue
		}
		if u.ID != viewerUserID && u.Status == enum.UserStatusActive && effectiveCardVisibility(u.CardVisibility) == enum.CardVisibilityPrivate {
			if friends != nil && !seenPrivate[u.ID] {
				seenPrivate[u.ID] = true
				privateTargetIDs = append(privateTargetIDs, u.ID)
			}
			continue
		}
		if cardNum := visibleCardForUser(viewerUserID, u, false); cardNum != nil {
			result[u.ID] = cardNum
		}
	}

	if len(privateTargetIDs) > 0 && friends != nil && viewerUserID > 0 {
		accepted, err := friends.FindAcceptedFriendIDs(ctx, viewerUserID, privateTargetIDs)
		if err != nil {
			return nil, err
		}
		for _, targetID := range privateTargetIDs {
			if !accepted[targetID] {
				continue
			}
			for _, u := range users {
				if u != nil && u.ID == targetID {
					if cardNum := visibleCardForUser(viewerUserID, u, true); cardNum != nil {
						result[u.ID] = cardNum
					}
					break
				}
			}
		}
	}

	return result, nil
}

func resolveMemberCardNumbers(
	ctx context.Context,
	viewerUserID int64,
	members []entity.GroupMember,
	friends domainDB.FriendshipRepository,
) (map[int64]*string, error) {
	users := make([]*entity.User, 0, len(members))
	for i := range members {
		if members[i].User != nil {
			users = append(users, members[i].User)
		}
	}
	return resolveVisibleCardNumbers(ctx, viewerUserID, users, friends)
}
