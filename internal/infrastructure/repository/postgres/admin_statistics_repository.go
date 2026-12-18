package postgres

import (
	"context"
	"database/sql"
	"time"

	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type adminStatisticsRepository struct {
	db database.Database
}

func NewAdminStatisticsRepository(db database.Database) domainDB.AdminStatisticsRepository {
	return &adminStatisticsRepository{db: db}
}

func (r *adminStatisticsRepository) snapshot(ctx context.Context, read func(*gorm.DB) error) error {
	return r.db.GetGormDB().WithContext(ctx).Transaction(read,
		&sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
}

func (r *adminStatisticsRepository) Performance(ctx context.Context, start, end time.Time, bucket, timezone string) (domainDB.AdminPerformance, error) {
	result := domainDB.AdminPerformance{UserGrowth: []domainDB.AdminGrowthRow{}}
	var from *time.Time
	if !start.IsZero() {
		from = &start
	}
	args := []any{sql.Named("from", from), sql.Named("until", end), sql.Named("bucket", bucket), sql.Named("zone", timezone)}
	err := r.snapshot(ctx, func(tx *gorm.DB) error {
		if err := tx.Raw(adminPerformanceTotals, args...).Scan(&result).Error; err != nil {
			return err
		}
		return tx.Raw(adminUserGrowth, args...).Scan(&result.UserGrowth).Error
	})
	return result, err
}

func (r *adminStatisticsRepository) Overview(ctx context.Context, now time.Time) (domainDB.AdminOverview, error) {
	var result domainDB.AdminOverview
	err := r.snapshot(ctx, func(tx *gorm.DB) error {
		if err := tx.Raw(adminUserOverview, now.Add(-30*24*time.Hour), now).Scan(&result.Users).Error; err != nil {
			return err
		}

		var groups struct {
			domainDB.AdminGroupStatistics `gorm:"embedded"`
			domainDB.AdminToolStatistics  `gorm:"embedded"`
		}
		if err := tx.Raw(adminGroupOverview, sql.Named("as_of", now), sql.Named("cutoff", now.Add(-7*24*time.Hour))).Scan(&groups).Error; err != nil {
			return err
		}
		result.Groups, result.Tools = groups.AdminGroupStatistics, groups.AdminToolStatistics

		if err := tx.Raw(adminWalletOverview).Scan(&result.Wallets).Error; err != nil {
			return err
		}
		var best domainDB.AdminTokenPackageStatistics
		query := tx.Raw(adminBestSellingPackage).Scan(&best)
		if query.Error != nil {
			return query.Error
		}
		if query.RowsAffected > 0 {
			result.Wallets.BestSellingPackage = &best
		}
		return tx.Raw(adminReportOverview).Scan(&result.Reports).Error
	})
	return result, err
}

func (r *adminStatisticsRepository) Rankings(ctx context.Context) (domainDB.AdminRankings, error) {
	var result domainDB.AdminRankings
	err := r.snapshot(ctx, func(tx *gorm.DB) error {
		for _, ranking := range []struct {
			query string
			rows  *[]domainDB.AdminRankRow
		}{
			{adminRankBuyers, &result.TokenBuyers},
			{adminRankGroupSizes, &result.GroupSizes},
			{adminRankPremiumSpend, &result.PremiumSpend},
			{adminRankStorage, &result.GroupStorage},
			{adminRankTrips, &result.LongestTrips},
		} {
			*ranking.rows = []domainDB.AdminRankRow{}
			if err := tx.Raw(ranking.query).Scan(ranking.rows).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}

const adminPerformanceTotals = `
SELECT
    (SELECT count(*) FROM users
      WHERE deleted_at IS NULL AND created_at >= COALESCE(CAST(@from AS timestamptz), '-infinity')
        AND created_at < @until) AS new_users,
    (SELECT count(*) FROM groups
      WHERE deleted_at IS NULL AND created_at >= COALESCE(CAST(@from AS timestamptz), '-infinity')
        AND created_at < @until) AS new_groups,
    purchase.tokens AS tokens_sold,
    purchase.amount AS purchase_amount_toman,
    (SELECT COALESCE(sum(w.token_amount), 0)::bigint FROM group_premium_quotes q
      JOIN wallet_transactions w ON w.id = q.wallet_transaction_id
      WHERE w.status = 'SUCCEEDED' AND w.type = 'SPEND'
        AND w.created_at >= COALESCE(CAST(@from AS timestamptz), '-infinity')
        AND w.created_at < @until) AS premium_tokens_spent
FROM (
    SELECT COALESCE(sum(token_amount), 0)::bigint AS tokens,
           COALESCE(sum(amount_toman), 0)::bigint AS amount
      FROM wallet_transactions
     WHERE type = 'PURCHASE' AND status = 'SUCCEEDED'
       AND created_at >= COALESCE(CAST(@from AS timestamptz), '-infinity')
       AND created_at < @until
) purchase`

const adminUserGrowth = `
WITH counts AS (
    SELECT date_trunc(@bucket, created_at AT TIME ZONE @zone) AS bucket_start, count(*) AS count
      FROM users
     WHERE deleted_at IS NULL AND created_at >= COALESCE(CAST(@from AS timestamptz), '-infinity')
       AND created_at < @until
     GROUP BY 1
), bounds AS (
    SELECT COALESCE(date_trunc(@bucket, CAST(@from AS timestamptz) AT TIME ZONE @zone),
                    (SELECT min(bucket_start) FROM counts)) AS first_bucket,
           date_trunc(@bucket, (CAST(@until AS timestamptz) - interval '1 microsecond') AT TIME ZONE @zone) AS last_bucket
)
SELECT to_char(b.bucket_start, 'YYYY-MM-DD') AS day, COALESCE(c.count, 0) AS count
  FROM bounds
 CROSS JOIN LATERAL generate_series(first_bucket, last_bucket,
    CASE WHEN @bucket = 'month' THEN interval '1 month' ELSE interval '1 day' END) AS b(bucket_start)
  LEFT JOIN counts c USING (bucket_start)
 ORDER BY b.bucket_start`

const adminUserOverview = `
SELECT count(*) AS total,
       (SELECT count(*) FROM users active WHERE active.deleted_at IS NULL
         AND active.last_login_at >= ? AND active.last_login_at <= ?) AS logged_in_last_30_days,
       count(*) FILTER (WHERE EXISTS (
           SELECT 1 FROM wallet_transactions w WHERE w.user_id = u.id AND w.type = 'PURCHASE' AND w.status = 'SUCCEEDED'
       )) AS token_buyers,
       count(*) FILTER (WHERE NOT EXISTS (
           SELECT 1 FROM group_members m JOIN groups g ON g.id = m.group_id
            WHERE m.user_id = u.id AND m.status = 'ACTIVE' AND m.left_at IS NULL AND g.deleted_at IS NULL
       )) AS without_group,
       count(*) FILTER (WHERE u.blocked_at IS NOT NULL AND u.status = 'INACTIVE') AS blocked,
       count(*) FILTER (WHERE p.full_name AND p.profile_photo AND p.verified_email
                                  AND p.verified_phone AND p.telegram_connected AND p.card_number) AS complete_profiles
  FROM users u CROSS JOIN LATERAL profile_completion_steps(u) p
 WHERE u.deleted_at IS NULL`

const adminGroupOverview = `
WITH expenses_by_group AS (
    SELECT group_id, count(*) AS count, sum(total_amount_toman) AS total
      FROM expenses WHERE deleted_at IS NULL AND expense_type = 'NORMAL' GROUP BY group_id
), members_by_group AS (
    SELECT group_id, count(*) AS count
      FROM group_members WHERE status = 'ACTIVE' AND left_at IS NULL GROUP BY group_id
), receipts_by_group AS (
    SELECT group_id, count(*) AS count FROM settlements WHERE deleted_at IS NULL GROUP BY group_id
), polls_by_group AS (
    SELECT group_id, count(*) AS count FROM polls WHERE deleted_at IS NULL GROUP BY group_id
), draws_by_group AS (
    SELECT group_id, count(*) AS count FROM lucky_draws WHERE deleted_at IS NULL GROUP BY group_id
), storage_by_group AS (
    SELECT group_id, sum(file_size_bytes) AS bytes
      FROM attachments WHERE deleted_at IS NULL AND group_id IS NOT NULL GROUP BY group_id
), recently_active AS (
    SELECT group_id FROM expenses WHERE GREATEST(updated_at, deleted_at) >= @cutoff
    UNION
    SELECT group_id FROM settlements WHERE GREATEST(updated_at, deleted_at) >= @cutoff
    UNION
    SELECT group_id FROM polls WHERE GREATEST(updated_at, deleted_at) >= @cutoff
    UNION
    SELECT p.group_id FROM poll_votes v JOIN polls p ON p.id = v.poll_id
     WHERE GREATEST(v.updated_at, v.deleted_at) >= @cutoff
    UNION
    SELECT group_id FROM checklist_items WHERE GREATEST(updated_at, deleted_at) >= @cutoff
    UNION
    SELECT group_id FROM lucky_draws WHERE GREATEST(updated_at, deleted_at) >= @cutoff
    UNION
    SELECT m.group_id FROM gallery_media m JOIN attachments a ON a.id = m.attachment_id
     WHERE a.type = 'GALLERY_IMAGE' AND GREATEST(m.updated_at, m.deleted_at) >= @cutoff
)
SELECT count(*) AS total,
       count(*) FILTER (WHERE g.status = 'ACTIVE') AS active,
       count(*) FILTER (WHERE g.status = 'SETTLING') AS settling,
       count(*) FILTER (WHERE g.status = 'CLOSED') AS archived,
       count(*) FILTER (WHERE g.is_premium) AS premium,
       count(*) FILTER (WHERE NOT g.is_premium) AS regular,
       COALESCE(avg(COALESCE(m.count, 0)), 0) AS average_members,
       avg(EXTRACT(epoch FROM (g.closed_at - g.created_at)) / 86400)
           FILTER (WHERE g.status = 'CLOSED' AND g.closed_at >= g.created_at AND g.closed_at <= @as_of) AS average_lifetime_days,
       COALESCE(avg(e.total), 0) AS average_expense_toman,
       COALESCE(avg(COALESCE(a.bytes, 0)), 0) AS average_storage_bytes,
       count(*) FILTER (WHERE g.status = 'ACTIVE' AND g.created_at <= @cutoff AND recent.group_id IS NULL) AS inactive_last_seven_days,
       COALESCE(avg(COALESCE(e.count, 0)), 0) AS average_expenses,
       COALESCE(avg(COALESCE(r.count, 0)), 0) AS average_receipts,
       COALESCE(avg(COALESCE(p.count, 0)), 0) AS average_polls,
       COALESCE(avg(COALESCE(d.count, 0)), 0) AS average_lucky_draws
  FROM groups g
  LEFT JOIN expenses_by_group e ON e.group_id = g.id
  LEFT JOIN members_by_group m ON m.group_id = g.id
  LEFT JOIN receipts_by_group r ON r.group_id = g.id
  LEFT JOIN polls_by_group p ON p.group_id = g.id
  LEFT JOIN draws_by_group d ON d.group_id = g.id
  LEFT JOIN storage_by_group a ON a.group_id = g.id
  LEFT JOIN recently_active recent ON recent.group_id = g.id
 WHERE g.deleted_at IS NULL`

const adminWalletOverview = `
SELECT (SELECT COALESCE(sum(wallet), 0)::bigint FROM users WHERE deleted_at IS NULL) AS remaining_tokens,
       avg(q.member_limit) AS average_premium_members,
       avg(q.extra_days) AS average_premium_days,
       avg(q.added_storage_bytes) AS average_premium_storage_bytes
  FROM group_premium_quotes q JOIN wallet_transactions w ON w.id = q.wallet_transaction_id
 WHERE q.is_initial AND w.type = 'SPEND' AND w.status = 'SUCCEEDED'`

const adminBestSellingPackage = `
SELECT package_id, token_amount, count(*) AS sales FROM wallet_transactions
 WHERE type = 'PURCHASE' AND status = 'SUCCEEDED' AND package_id IS NOT NULL
 GROUP BY package_id, token_amount ORDER BY sales DESC, package_id, token_amount LIMIT 1`

const adminReportOverview = `
SELECT count(*) FILTER (WHERE status IN ('PENDING','UNDER_REVIEW')) AS open,
       avg(EXTRACT(epoch FROM (resolved_at - created_at)) / 3600)
           FILTER (WHERE status IN ('RESOLVED','REJECTED','DISMISSED') AND resolved_at >= created_at) AS average_response_hours
  FROM admin_reports WHERE deleted_at IS NULL`

const adminRankBuyers = `
SELECT u.id, u.name, sum(w.token_amount)::bigint AS value
  FROM wallet_transactions w JOIN users u ON u.id = w.user_id
 WHERE w.type = 'PURCHASE' AND w.status = 'SUCCEEDED' AND u.deleted_at IS NULL
 GROUP BY u.id, u.name ORDER BY value DESC, u.id LIMIT 5`

const adminRankGroupSizes = `
SELECT g.id, g.title AS name, count(*) AS value
  FROM group_members m JOIN groups g ON g.id = m.group_id
 WHERE m.status = 'ACTIVE' AND m.left_at IS NULL AND g.deleted_at IS NULL
 GROUP BY g.id, g.title ORDER BY value DESC, g.id LIMIT 5`

const adminRankPremiumSpend = `
SELECT g.id, g.title AS name, sum(w.token_amount)::bigint AS value
  FROM group_premium_quotes q JOIN groups g ON g.id = q.group_id
  JOIN wallet_transactions w ON w.id = q.wallet_transaction_id
 WHERE w.type = 'SPEND' AND w.status = 'SUCCEEDED' AND g.deleted_at IS NULL
 GROUP BY g.id, g.title ORDER BY value DESC, g.id LIMIT 5`

const adminRankStorage = `
SELECT g.id, g.title AS name, sum(a.file_size_bytes)::bigint AS value
  FROM attachments a JOIN groups g ON g.id = a.group_id
 WHERE a.deleted_at IS NULL AND g.deleted_at IS NULL AND a.file_size_bytes > 0
 GROUP BY g.id, g.title ORDER BY value DESC, g.id LIMIT 5`

const adminRankTrips = `
SELECT g.id, g.title AS name, max(t.end_date - t.start_date + 1)::bigint AS value
  FROM trip_suggestions t JOIN groups g ON g.id = t.group_id
 WHERE t.status = 'COMPLETED' AND t.deleted_at IS NULL AND g.deleted_at IS NULL
 GROUP BY g.id, g.title ORDER BY value DESC, g.id LIMIT 5`
