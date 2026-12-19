package dto

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

type BlockAccountResponse struct {
	UserResponse
	BlockedAt *time.Time `json:"blocked_at"`
}

type UserPreviewResponse struct {
	ID                 int64   `json:"id"`
	Name               string  `json:"name"`
	AvatarAttachmentID *int64  `json:"avatar_attachment_id"`
	AvatarURL          *string `json:"avatar_url"`
	CardNumber         *string `json:"card_number,omitempty"`
}

type UpdateProfileRequest struct {
	Name           string              `json:"name" binding:"required,min=2,max=100"`
	CardNumber     *string             `json:"card_number"`
	CardVisibility enum.CardVisibility `json:"card_visibility" binding:"required,oneof=FULL_PRIVATE PRIVATE PUBLIC"`
}

type ChangeEmailRequest struct {
	Email string `json:"email" binding:"required,email"`
}

type ChangePhoneRequest struct {
	Phone string `json:"phone" binding:"required,min=10,max=20"`
}

type WalletResponse struct {
	Wallet  int64  `json:"wallet"`
	Message string `json:"message,omitempty"`
}

type ChangeUserRoleRequest struct {
	Role enum.UserRole `json:"role" binding:"required,oneof=USER ADMIN"`
}

type AdminUserFilterRequest struct {
	Status *enum.UserStatus `form:"status"`
	Role   *enum.UserRole   `form:"role"`
	Search *string          `form:"search"`
}
