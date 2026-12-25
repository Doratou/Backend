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
	Status             *enum.UserStatus                  `form:"status"`
	Role               *enum.UserRole                    `form:"role"`
	Search             *string                           `form:"search"`
	RegistrationMethod *enum.AdminUserRegistrationMethod `form:"registration_method" binding:"omitempty,oneof=EMAIL PHONE UNKNOWN"`
	HasPremiumGroup    *bool                             `form:"has_premium_group"`
	MinWallet          *int64                            `form:"min_wallet" binding:"omitempty,gte=0"`
	MaxWallet          *int64                            `form:"max_wallet" binding:"omitempty,gte=0"`
	CreatedFrom        *time.Time                        `form:"created_from" time_format:"2006-01-02T15:04:05Z07:00"`
	CreatedBefore      *time.Time                        `form:"created_before" time_format:"2006-01-02T15:04:05Z07:00"`
	Sort               enum.AdminUserSort                `form:"sort" binding:"omitempty,oneof=NEWEST OLDEST NAME_ASC WALLET_DESC WALLET_ASC GROUP_COUNT_DESC"`
}

type AdminUserResponse struct {
	UserResponse
	AvatarURL          *string                          `json:"avatar_url"`
	GroupCount         int64                            `json:"group_count"`
	HasPremiumGroup    bool                             `json:"has_premium_group"`
	TelegramConnected  bool                             `json:"telegram_connected"`
	BlockedAt          *time.Time                       `json:"blocked_at"`
	RegistrationMethod enum.AdminUserRegistrationMethod `json:"registration_method"`
}

type AdminUpdateProfileRequest struct {
	Name               *string `json:"name"`
	AvatarAttachmentID *int64  `json:"avatar_attachment_id" binding:"omitempty,gte=0"`
}
