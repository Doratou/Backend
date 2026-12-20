package dto

import (
	"github.com/Doratou/Backend/internal/domain/enum"
	db "github.com/Doratou/Backend/internal/domain/repository/DB"
)

type AdminGroupListRequest struct {
	Page       int                 `form:"page,default=1" binding:"min=1"`
	Limit      int                 `form:"limit,default=20" binding:"min=1,max=100"`
	Status     *string             `form:"status"`
	IsPremium  *string             `form:"is_premium"`
	Search     string              `form:"search" binding:"max=150"`
	MinMembers *int64              `form:"min_members" binding:"omitempty,min=0"`
	MaxMembers *int64              `form:"max_members" binding:"omitempty,min=0"`
	Year       *string             `form:"year"`
	RecentDays *int                `form:"recent_days" binding:"omitempty,oneof=30"`
	SortBy     enum.AdminGroupSort `form:"sort_by,default=NEWEST" binding:"oneof=NEWEST OLDEST MOST_MEMBERS MOST_STORAGE LONGEST_ACTIVE"`
}
type AdminGroupResponse struct {
	db.AdminGroupRow
	CoverURL           *string `json:"cover_url"`
	OwnerAvatarURL     *string `json:"owner_avatar_url"`
	CanEdit            bool    `json:"can_edit"`
	CanRemoveMembers   bool    `json:"can_remove_members"`
	CanModerateContent bool    `json:"can_moderate_content"`
	CanSettle          bool    `json:"can_settle"`
	CanArchive         bool    `json:"can_archive"`
}
type AdminGroupListResponse struct {
	Items      []AdminGroupResponse `json:"items"`
	Counts     db.AdminGroupCounts  `json:"counts"`
	Pagination PaginationResponse   `json:"pagination"`
}
