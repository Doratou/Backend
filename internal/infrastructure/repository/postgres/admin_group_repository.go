package postgres

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Doratou/Backend/internal/domain/enum"
	db "github.com/Doratou/Backend/internal/domain/repository/DB"
	"gorm.io/gorm"
)

// Counts and page share a snapshot. Restrict base groups before aggregating
// membership and storage.
func (r *groupRepository) ListAdminGroups(ctx context.Context, f db.AdminGroupFilter, limit, offset int) ([]db.AdminGroupRow, db.AdminGroupCounts, int64, error) {
	where := []string{"g.deleted_at IS NULL"}
	args := []any{}
	if f.ID > 0 {
		where = append(where, "g.id = ?")
		args = append(args, f.ID)
	}
	if f.IsPremium != nil {
		where = append(where, "g.is_premium = ?")
		args = append(args, *f.IsPremium)
	}
	if f.Search != "" {
		where = append(where, "(strpos(lower(g.title),lower(?)) > 0 OR strpos(lower(coalesce(u.name,'')),lower(?)) > 0 OR CAST(g.id AS text) = ?)")
		args = append(args, f.Search, f.Search, f.Search)
	}
	if f.CreatedFrom != nil {
		where = append(where, "g.created_at >= ?")
		args = append(args, *f.CreatedFrom)
	}
	if f.CreatedTo != nil {
		where = append(where, "g.created_at < ?")
		args = append(args, *f.CreatedTo)
	}
	cte := `WITH base AS (
 SELECT g.id, g.title, g.description, g.created_by_user_id, coalesce(u.name,'') AS owner_name,
 u.avatar_attachment_id AS owner_avatar_attachment_id, g.cover_attachment_id, g.status, g.is_premium,
 g.premium_until, g.archived_at, g.closed_at, g.created_at, g.updated_at
 FROM groups g LEFT JOIN users u ON u.id=g.created_by_user_id AND u.deleted_at IS NULL WHERE ` + strings.Join(where, " AND ") + `
 ), measured AS (
 SELECT b.*, coalesce(m.member_count,0) AS member_count, coalesce(a.storage_used_bytes,0) AS storage_used_bytes,
 greatest(0,floor(extract(epoch FROM (coalesce(b.archived_at,b.closed_at,now())-b.created_at))))::bigint AS active_duration_seconds
 FROM base b
 LEFT JOIN (SELECT gm.group_id,count(*) AS member_count FROM group_members gm JOIN base b ON b.id=gm.group_id
 WHERE gm.status='ACTIVE' AND gm.left_at IS NULL GROUP BY gm.group_id) m ON m.group_id=b.id
 LEFT JOIN (SELECT a.group_id,coalesce(sum(a.file_size_bytes),0)::bigint AS storage_used_bytes FROM attachments a JOIN base b ON b.id=a.group_id
 WHERE a.deleted_at IS NULL AND NOT a.settlement_storage GROUP BY a.group_id) a ON a.group_id=b.id
 ), filtered AS (SELECT * FROM measured WHERE TRUE`
	if f.MinMembers != nil {
		cte += " AND member_count >= ?"
		args = append(args, *f.MinMembers)
	}
	if f.MaxMembers != nil {
		cte += " AND member_count <= ?"
		args = append(args, *f.MaxMembers)
	}
	cte += ") "
	var counts db.AdminGroupCounts
	rows := make([]db.AdminGroupRow, 0)
	var total int64
	err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(cte+`SELECT count(*) AS "all", count(*) FILTER(WHERE status='ACTIVE') AS active, count(*) FILTER(WHERE status='SETTLING') AS settling, count(*) FILTER(WHERE status='CLOSED') AS closed FROM filtered`, args...).Scan(&counts).Error; err != nil {
			return err
		}
		total = counts.All
		query := cte + "SELECT * FROM filtered"
		if f.Status != nil {
			query += " WHERE status=?"
			args = append(args, *f.Status)
			switch *f.Status {
			case enum.GroupStatusActive:
				total = counts.Active
			case enum.GroupStatusSettling:
				total = counts.Settling
			case enum.GroupStatusClosed:
				total = counts.Closed
			}
		}
		order := map[enum.AdminGroupSort]string{enum.AdminGroupSortNewest: "created_at DESC, id DESC", enum.AdminGroupSortOldest: "created_at ASC, id ASC", enum.AdminGroupSortMostMembers: "member_count DESC, id DESC", enum.AdminGroupSortMostStorage: "storage_used_bytes DESC, id DESC", enum.AdminGroupSortLongestActive: "active_duration_seconds DESC, id DESC"}[f.SortBy]
		if order == "" {
			order = "created_at DESC, id DESC"
		}
		return tx.Raw(query+" ORDER BY "+order+" LIMIT ? OFFSET ?", append(args, limit, offset)...).Scan(&rows).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return rows, counts, total, settlementPersistenceError(err)
}
