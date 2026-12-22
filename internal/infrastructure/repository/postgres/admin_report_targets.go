package postgres

import (
	"context"

	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

func (r *adminReportRepository) HasGroupHistory(ctx context.Context, userID, groupID int64) (bool, error) {
	var exists bool
	err := r.getDB(ctx).Raw(`SELECT EXISTS (
		SELECT 1 FROM group_members m JOIN groups g ON g.id = m.group_id
		WHERE m.user_id = ? AND m.group_id = ? AND g.deleted_at IS NULL
	)`, userID, groupID).Scan(&exists).Error
	return exists, reportPersistenceError(err)
}

func (r *adminReportRepository) HasSharedGroupHistory(ctx context.Context, reporterID, reportedID int64, groupID *int64) (bool, error) {
	var exists bool
	query := r.getDB(ctx).Table("group_members AS a").
		Joins("JOIN group_members b ON a.group_id = b.group_id").
		Joins("JOIN groups g ON g.id = a.group_id AND g.deleted_at IS NULL").
		Where("a.user_id = ? AND b.user_id = ?", reporterID, reportedID)
	if groupID != nil {
		query = query.Where("a.group_id = ?", *groupID)
	}
	err := r.getDB(ctx).Raw("SELECT EXISTS (?)", query.Select("1")).Scan(&exists).Error
	return exists, reportPersistenceError(err)
}

func (r *adminReportRepository) ListTargetGroups(ctx context.Context, userID int64, limit, offset int) ([]domainDB.ReportTargetGroup, int64, error) {
	rows := make([]domainDB.ReportTargetGroup, 0)
	q := r.getDB(ctx).Table("groups g").
		Joins("JOIN group_members viewer ON viewer.group_id = g.id AND viewer.user_id = ?", userID).
		Where("g.deleted_at IS NULL")
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, reportPersistenceError(err)
	}
	err := q.Select(`g.id, g.title, g.status, g.cover_attachment_id,
		(viewer.status <> 'ACTIVE' OR viewer.left_at IS NOT NULL) AS is_former_member,
		(SELECT count(*) FROM group_members m WHERE m.group_id = g.id AND m.status = 'ACTIVE' AND m.left_at IS NULL) AS member_count`).
		Order("g.created_at DESC, g.id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	return rows, total, reportPersistenceError(err)
}

func (r *adminReportRepository) ListTargetMembers(ctx context.Context, userID, groupID int64, limit, offset int) ([]domainDB.ReportTargetMember, int64, error) {
	rows := make([]domainDB.ReportTargetMember, 0)
	q := r.getDB(ctx).Table("group_members m").
		Joins("JOIN groups g ON g.id = m.group_id AND g.deleted_at IS NULL").
		Joins("JOIN group_members viewer ON viewer.group_id = m.group_id AND viewer.user_id = ?", userID).
		Joins("JOIN users u ON u.id = m.user_id AND u.deleted_at IS NULL").
		Where("m.group_id = ? AND m.user_id <> ?", groupID, userID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, reportPersistenceError(err)
	}
	err := q.Select(`m.id AS member_id, m.user_id, u.name, u.avatar_attachment_id,
		(m.status <> 'ACTIVE' OR m.left_at IS NOT NULL) AS is_former_member`).
		Order("is_former_member, u.name, m.id").Limit(limit).Offset(offset).Scan(&rows).Error
	return rows, total, reportPersistenceError(err)
}
