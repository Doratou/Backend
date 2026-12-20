package DB

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

type AdminGroupFilter struct {
	ID                     int64
	Status                 *enum.GroupStatus
	IsPremium              *bool
	Search                 string
	MinMembers, MaxMembers *int64
	CreatedFrom, CreatedTo *time.Time
	SortBy                 enum.AdminGroupSort
}
type AdminGroupRow struct {
	ID                      int64            `json:"id"`
	Title                   string           `json:"title"`
	Description             *string          `json:"description"`
	CreatedByUserID         int64            `json:"created_by_user_id"`
	OwnerName               string           `json:"owner_name"`
	OwnerAvatarAttachmentID *int64           `json:"owner_avatar_attachment_id"`
	CoverAttachmentID       *int64           `json:"cover_attachment_id"`
	Status                  enum.GroupStatus `json:"status"`
	IsPremium               bool             `json:"is_premium"`
	PremiumUntil            *time.Time       `json:"premium_until"`
	ArchivedAt              *time.Time       `json:"archived_at"`
	ClosedAt                *time.Time       `json:"closed_at"`
	CreatedAt               time.Time        `json:"created_at"`
	UpdatedAt               time.Time        `json:"updated_at"`
	MemberCount             int64            `json:"member_count"`
	StorageUsedBytes        int64            `json:"storage_used_bytes"`
	ActiveDurationSeconds   int64            `json:"active_duration_seconds"`
}
type AdminGroupCounts struct {
	All      int64 `json:"all"`
	Active   int64 `json:"active"`
	Settling int64 `json:"settling"`
	Closed   int64 `json:"closed"`
}
