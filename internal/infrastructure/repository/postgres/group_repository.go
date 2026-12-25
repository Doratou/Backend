package postgres

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domainrepo "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type groupRepository struct{ db database.Database }

func NewGroupRepository(db database.Database) domainrepo.GroupRepository {
	return &groupRepository{db: db}
}

func (r *groupRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func (r *groupRepository) CreateWithOwner(ctx context.Context, group *entity.Group) error {
	db := r.getDB(ctx)
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(group).Error; err != nil {
			return err
		}
		member := entity.GroupMember{GroupID: group.ID, UserID: group.CreatedByUserID, Status: enum.GroupMemberStatusActive}
		if err := tx.Create(&member).Error; err != nil {
			return err
		}
		return bindGroupCover(tx, group)
	})
	if err != nil {
		return settlementPersistenceError(err)
	}
	return nil
}

func (r *groupRepository) FindByID(ctx context.Context, id int64) (*entity.Group, int64, error) {
	var group entity.Group
	err := r.getDB(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, exception.ErrGroupNotFound
	}
	if err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	var count int64
	if err := r.getDB(ctx).Model(&entity.GroupMember{}).Where("group_id = ? AND status = ?", id, enum.GroupMemberStatusActive).Count(&count).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	return &group, count, nil
}

func (r *groupRepository) ExistsByID(ctx context.Context, id int64) (bool, error) {
	var count int64
	if err := r.getDB(ctx).Model(&entity.Group{}).Where("id = ? AND deleted_at IS NULL", id).Count(&count).Error; err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return count > 0, nil
}

func (r *groupRepository) ListActiveMembers(ctx context.Context, groupID int64) ([]entity.GroupMember, error) {
	var members []entity.GroupMember
	if err := r.getDB(ctx).Preload("User").Where("group_id = ? AND status = ?", groupID, enum.GroupMemberStatusActive).
		Order("joined_at ASC").Find(&members).Error; err != nil {
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return members, nil
}

func (r *groupRepository) FindActiveMemberByID(ctx context.Context, groupID, memberID int64) (*entity.GroupMember, error) {
	var member entity.GroupMember
	if err := r.getDB(ctx).Where("group_id = ? AND id = ? AND status = ?", groupID, memberID, enum.GroupMemberStatusActive).First(&member).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, exception.ErrGroupMemberNotFound
		}
		return nil, exception.Wrap(exception.ErrInternal, err)
	}
	return &member, nil
}

func (r *groupRepository) SetMemberInactive(ctx context.Context, groupID, userID int64) error {
	return r.setMemberInactive(ctx, groupID, "user_id", userID)
}

func (r *groupRepository) SetMemberInactiveByID(ctx context.Context, groupID, memberID int64) error {
	return r.setMemberInactive(ctx, groupID, "id", memberID)
}

func (r *groupRepository) setMemberInactive(ctx context.Context, groupID int64, idColumn string, id int64) error {
	err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		var group entity.Group
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&group, groupID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return exception.ErrGroupNotFound
			}
			return err
		}
		if group.Status == enum.GroupStatusClosed {
			return exception.ErrGroupClosed
		}
		if !group.IsActiveAt(time.Now()) {
			return exception.ErrGroupInactive
		}
		if idColumn == "id" {
			var member entity.GroupMember
			if err := tx.Where("group_id = ? AND id = ?", groupID, id).First(&member).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return exception.ErrGroupMemberNotFound
				}
				return err
			}
			if member.UserID == group.CreatedByUserID {
				return exception.ErrGroupOwnerCannotBeRemoved
			}
		}
		result := tx.Model(&entity.GroupMember{}).Where("group_id = ? AND "+idColumn+" = ? AND status = ?", groupID, id, enum.GroupMemberStatusActive).
			Updates(map[string]any{"status": enum.GroupMemberStatusInactive, "left_at": gorm.Expr("CURRENT_TIMESTAMP")})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return exception.ErrGroupMemberNotFound
		}
		return nil
	})
	return settlementPersistenceError(err)
}

func (r *groupRepository) TransferOwnership(ctx context.Context, groupID, newOwnerID int64) error {
	err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		var group entity.Group
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted_at IS NULL", groupID).First(&group).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return exception.ErrGroupNotFound
			}
			return err
		}

		if group.Status == enum.GroupStatusClosed {
			return exception.ErrGroupClosed
		}
		if !group.IsActiveAt(time.Now()) {
			return exception.ErrGroupInactive
		}
		var member entity.GroupMember
		if err := tx.Where("group_id = ? AND user_id = ? AND status = ?", groupID, newOwnerID, enum.GroupMemberStatusActive).First(&member).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return exception.ErrGroupTransferTargetNotMember
			}
			return err
		}

		return tx.Model(&entity.Group{}).Where("id = ?", groupID).Update("created_by_user_id", newOwnerID).Error
	})
	if err != nil {
		var appErr *exception.AppError
		if errors.As(err, &appErr) {
			return err
		}
		return settlementPersistenceError(err)
	}
	return nil
}

type groupWithMemberCountRow struct {
	entity.Group
	MemberCount int64 `gorm:"column:member_count"`
}

func groupOrderClause(sortBy enum.GroupSortBy) string {
	switch sortBy {
	case enum.GroupSortByOldest:
		return "groups.created_at ASC"
	case enum.GroupSortByTitleAsc:
		return "groups.title ASC, groups.created_at DESC"
	case enum.GroupSortByMostMembers:
		return "member_count DESC, groups.created_at DESC"
	case enum.GroupSortByArchivedAt:
		return "groups.archived_at DESC NULLS LAST, groups.created_at DESC"
	default:
		return "groups.created_at DESC"
	}
}

func (r *groupRepository) FindByMember(ctx context.Context, userID int64, filter domainrepo.GroupListFilter, limit, offset int) ([]domainrepo.GroupWithMemberCount, int64, error) {
	query := r.getDB(ctx).Model(&entity.Group{}).Joins("JOIN group_members ON group_members.group_id = groups.id").
		Where("group_members.user_id = ? AND group_members.status = ? AND groups.deleted_at IS NULL", userID, enum.GroupMemberStatusActive)
	if filter.Status != nil {
		query = query.Where("groups.status = ?", *filter.Status)
	}
	if filter.IsPremium != nil {
		query = query.Where("groups.is_premium = ?", *filter.IsPremium)
	}
	if filter.Role != nil {
		switch *filter.Role {
		case enum.GroupMemberRoleOwner:
			query = query.Where("groups.created_by_user_id = ?", userID)
		case enum.GroupMemberRoleMember:
			query = query.Where("groups.created_by_user_id <> ?", userID)
		}
	}
	if filter.CreatedFrom != nil {
		query = query.Where("groups.created_at >= ?", *filter.CreatedFrom)
	}
	if filter.CreatedTo != nil {
		query = query.Where("groups.created_at < ?", *filter.CreatedTo)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var rows []groupWithMemberCountRow
	if err := query.
		Select("groups.*, (SELECT COUNT(*) FROM group_members gm WHERE gm.group_id = groups.id AND gm.status = ?) AS member_count", enum.GroupMemberStatusActive).
		Order(groupOrderClause(filter.SortBy)).
		Limit(limit).
		Offset(offset).
		Scan(&rows).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	items := make([]domainrepo.GroupWithMemberCount, 0, len(rows))
	for i := range rows {
		items = append(items, domainrepo.GroupWithMemberCount{
			Group:       rows[i].Group,
			MemberCount: rows[i].MemberCount,
		})
	}
	return items, total, nil
}

func (r *groupRepository) FindAll(ctx context.Context, status *enum.GroupStatus, limit, offset int) ([]entity.Group, int64, error) {
	var groups []entity.Group
	query := r.getDB(ctx).Model(&entity.Group{}).Where("groups.deleted_at IS NULL")
	if status != nil {
		query = query.Where("groups.status = ?", *status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	if err := query.Order("groups.created_at DESC").Limit(limit).Offset(offset).Find(&groups).Error; err != nil {
		return nil, 0, exception.Wrap(exception.ErrInternal, err)
	}
	return groups, total, nil
}

func (r *groupRepository) Update(ctx context.Context, group *entity.Group) error {
	if err := r.getDB(ctx).Model(&entity.Group{}).Where("id = ? AND deleted_at IS NULL", group.ID).Updates(map[string]interface{}{"title": group.Title, "description": group.Description}).Error; err != nil {
		return settlementPersistenceError(err)
	}
	return nil
}

func (r *groupRepository) UpdateAdminInfo(ctx context.Context, groupID int64, title, description *string) error {
	return settlementPersistenceError(r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		var group entity.Group
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&group, groupID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return exception.ErrGroupNotFound
			}
			return err
		}
		if !group.IsActiveAt(time.Now()) {
			return exception.ErrGroupInactive
		}
		updates := map[string]any{}
		if title != nil {
			updates["title"] = *title
		}
		if description != nil {
			updates["description"] = *description
		}
		return tx.Model(&group).Updates(updates).Error
	}))
}
func (r *groupRepository) UpdateCover(ctx context.Context, group *entity.Group) error {
	return settlementPersistenceError(r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		var current entity.Group
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, group.ID).Error; err != nil {
			return err
		}
		group.CreatedByUserID = current.CreatedByUserID
		if !current.IsActiveAt(time.Now()) {
			return exception.ErrGroupInactive
		}
		actor := groupadmin.Actor(ctx, group.ID, groupadmin.Cover)
		if actor == 0 {
			actor = group.CreatedByUserID
		}
		if err := bindGroupCoverByUser(tx, group, actor); err != nil {
			return err
		}
		return tx.Model(&current).Update("cover_attachment_id", group.CoverAttachmentID).Error
	}))
}

func bindGroupCover(tx *gorm.DB, group *entity.Group) error {
	return bindGroupCoverByUser(tx, group, group.CreatedByUserID)
}
func bindGroupCoverByUser(tx *gorm.DB, group *entity.Group, actor int64) error {
	if group.CoverAttachmentID == nil {
		return nil
	}
	result := tx.Model(&entity.Attachment{}).
		Where("id = ? AND uploaded_by_user_id = ? AND type = ? AND (group_id IS NULL OR group_id = ?)", *group.CoverAttachmentID, actor, enum.AttachmentTypeGroupCover, group.ID).
		Update("group_id", group.ID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return exception.ErrAttachmentForbidden
	}
	return nil
}

func (r *groupRepository) SetStatus(ctx context.Context, groupID int64, status enum.GroupStatus) error {
	if !status.IsValid() {
		return exception.ErrGroupInvalidStatus
	}
	err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		var group entity.Group
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&group, groupID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return exception.ErrGroupNotFound
			}
			return err
		}
		if group.Status == status {
			return nil
		}
		updates := map[string]any{"status": status}
		if status == enum.GroupStatusSettling {
			updates["archived_at"] = gorm.Expr("CURRENT_TIMESTAMP")
		}
		if status == enum.GroupStatusClosed {
			updates["closed_at"] = gorm.Expr("CURRENT_TIMESTAMP")
		}
		return tx.Model(&group).Updates(updates).Error
	})
	return settlementPersistenceError(err)
}

func (r *groupRepository) Delete(ctx context.Context, groupID int64) error {
	if err := r.getDB(ctx).Delete(&entity.Group{}, groupID).Error; err != nil {
		return settlementPersistenceError(err)
	}
	return nil
}

func (r *groupRepository) CloneWithMembers(ctx context.Context, sourceGroupID int64, newGroup *entity.Group) error {
	if err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(newGroup).Error; err != nil {
			return err
		}
		var members []entity.GroupMember
		if err := tx.Where("group_id = ? AND status = ?", sourceGroupID, enum.GroupMemberStatusActive).Find(&members).Error; err != nil {
			return err
		}
		copies := []entity.GroupMember{{GroupID: newGroup.ID, UserID: newGroup.CreatedByUserID, Status: enum.GroupMemberStatusActive}}
		for _, member := range members {
			if member.UserID == newGroup.CreatedByUserID {
				continue
			}
			copies = append(copies, entity.GroupMember{GroupID: newGroup.ID, UserID: member.UserID, Status: enum.GroupMemberStatusActive})
		}
		sort.Slice(copies, func(i, j int) bool { return copies[i].UserID < copies[j].UserID })
		return tx.Create(&copies).Error
	}); err != nil {
		return settlementPersistenceError(err)
	}
	return nil
}

func (r *groupRepository) IsActiveMember(ctx context.Context, groupID, userID int64) (bool, error) {
	var count int64
	err := r.getDB(ctx).Model(&entity.GroupMember{}).Where("group_id = ? AND user_id = ? AND status = ?", groupID, userID, enum.GroupMemberStatusActive).Count(&count).Error
	if err != nil {
		return false, exception.Wrap(exception.ErrInternal, err)
	}
	return count > 0, nil
}
