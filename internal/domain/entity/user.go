package entity

import (
	"time"

	"github.com/Doratou/Backend/internal/domain/enum"
)

// User represents an authenticated account in Doratou.
type User struct {
	BaseEntity
	Name                string                            `gorm:"column:name;size:100;not null" json:"name"`
	FriendCode          string                            `gorm:"column:friend_code;size:15;not null;uniqueIndex:idx_users_friend_code;default:generate_user_friend_code();<-:create" json:"friend_code"`
	Email               *string                           `gorm:"column:email;size:255;uniqueIndex" json:"email,omitempty"`
	Phone               *string                           `gorm:"column:phone;size:16;uniqueIndex" json:"phone,omitempty"`
	PasswordHash        *string                           `gorm:"column:password_hash" json:"-"`
	IsEmailVerified     bool                              `gorm:"column:is_email_verified;not null;default:false" json:"is_email_verified"`
	IsPhoneVerified     bool                              `gorm:"column:is_phone_verified;not null;default:false" json:"is_phone_verified"`
	CardNumber          *string                           `gorm:"column:card_number;size:16" json:"card_number,omitempty"`
	CardVisibility      enum.CardVisibility               `gorm:"column:card_visibility;type:card_visibility;not null;default:'PRIVATE'" json:"card_visibility"`
	AvatarAttachmentID  *int64                            `gorm:"column:avatar_attachment_id" json:"avatar_attachment_id,omitempty"`
	AvatarAttachment    *Attachment                       `gorm:"foreignKey:AvatarAttachmentID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;" json:"avatar_attachment,omitempty"`
	SystemRole          enum.UserRole                     `gorm:"column:system_role;type:user_role;not null;default:'USER'" json:"system_role"`
	Status              enum.UserStatus                   `gorm:"column:status;type:user_status;not null;default:'ACTIVE'" json:"status"`
	RegistrationMethod  *enum.AdminUserRegistrationMethod `gorm:"column:registration_method" json:"-"`
	LastLoginAt         *time.Time                        `gorm:"column:last_login_at" json:"-"`
	BlockedAt           *time.Time                        `gorm:"column:blocked_at" json:"-"`
	AuthVersion         int64                             `gorm:"column:auth_version" json:"-"`
	Wallet              int64                             `gorm:"column:wallet;not null;default:0" json:"wallet"`
	TelegramChatID      *int64                            `gorm:"column:telegram_chat_id" json:"telegram_chat_id,omitempty"`
	TelegramUserID      *int64                            `gorm:"column:telegram_user_id" json:"telegram_user_id,omitempty"`
	UploadedAttachments []Attachment                      `gorm:"foreignKey:UploadedByUserID" json:"uploaded_attachments,omitempty"`
}

func (User) TableName() string {
	return "users"
}
