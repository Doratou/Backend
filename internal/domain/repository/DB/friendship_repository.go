package DB

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

type MutualGroup struct {
	ID                int64
	Title             string
	CoverAttachmentID *int64
	MemberCount       int64
}

type FriendshipRepository interface {
	Create(ctx context.Context, friendship *entity.Friendship) error
	ReopenRequest(ctx context.Context, friendship *entity.Friendship) error
	FindByID(ctx context.Context, id int64, lock bool) (*entity.Friendship, error)
	FindByUserPair(ctx context.Context, firstUserID, secondUserID int64) (*entity.Friendship, error)
	FindIncomingRequests(ctx context.Context, userID int64, limit, offset int) ([]*entity.Friendship, int64, error)
	FindOutgoingRequests(ctx context.Context, userID int64, limit, offset int) ([]*entity.Friendship, int64, error)
	FindFriends(ctx context.Context, userID int64, limit, offset int) ([]*entity.Friendship, int64, error)
	FindAcceptedFriendIDs(ctx context.Context, userID int64, targetUserIDs []int64) (map[int64]bool, error)
	CountMutualGroups(ctx context.Context, userID int64, friendIDs []int64) (map[int64]int64, error)
	FindMutualGroups(ctx context.Context, userID, friendID int64, limit, offset int) ([]MutualGroup, int64, error)
	Update(ctx context.Context, friendship *entity.Friendship, expectedStatus enum.FriendshipStatus) error
	DeleteByID(ctx context.Context, id int64, expectedStatus enum.FriendshipStatus) error
}
