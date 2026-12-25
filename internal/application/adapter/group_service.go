package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
)

type GroupService interface {
	ChangeStatus(ctx context.Context, userID int64, role enum.UserRole, groupID int64, req dto.ChangeGroupStatusRequest) (*dto.GroupResponse, error)
	Create(ctx context.Context, userID int64, req dto.CreateGroupRequest) (*dto.GroupResponse, error)
	ListMine(ctx context.Context, userID int64, filter dto.ListUserGroupsFilter, limit, offset int) ([]dto.GroupResponse, int64, error)
	ListAdminGroups(ctx context.Context, userID int64, req dto.AdminGroupListRequest) (*dto.AdminGroupListResponse, error)
	AdminGroupDetail(ctx context.Context, userID, groupID int64) (*dto.AdminGroupResponse, error)
	ListAll(ctx context.Context, status *string, limit, offset int) ([]dto.GroupResponse, int64, error)
	Get(ctx context.Context, userID int64, role enum.UserRole, groupID int64) (*dto.GroupResponse, error)
	ListMembers(ctx context.Context, userID int64, role enum.UserRole, groupID int64) ([]dto.GroupMemberResponse, error)
	RemoveMember(ctx context.Context, userID int64, role enum.UserRole, groupID, memberID int64) error
	LeaveGroup(ctx context.Context, userID, groupID int64) error
	TransferOwnership(ctx context.Context, userID int64, role enum.UserRole, groupID, newOwnerID int64) error
	Update(ctx context.Context, userID int64, role enum.UserRole, groupID int64, req dto.UpdateGroupRequest) (*dto.GroupResponse, error)
	ChangeCover(ctx context.Context, userID int64, role enum.UserRole, groupID int64, coverAttachmentID int64) (*dto.GroupResponse, error)
	Archive(ctx context.Context, userID int64, role enum.UserRole, groupID int64) error
	Delete(ctx context.Context, userID int64, role enum.UserRole, groupID int64) error
	Clone(ctx context.Context, userID int64, role enum.UserRole, groupID int64, req dto.CloneGroupRequest) (*dto.GroupResponse, error)
	IsActiveMember(ctx context.Context, groupID, userID int64) (bool, error)
}
