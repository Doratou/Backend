package DB

import (
	"context"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

// UserFilter defines query filtering parameters for listing users.
type UserFilter struct {
	Role               *enum.UserRole
	Status             *enum.UserStatus
	Search             *string
	RegistrationMethod *enum.AdminUserRegistrationMethod
	HasPremiumGroup    *bool
	MinWallet          *int64
	MaxWallet          *int64
	CreatedFrom        *time.Time
	CreatedBefore      *time.Time
	Sort               enum.AdminUserSort
}

type AdminUserMembership struct {
	UserID          int64
	GroupCount      int64
	HasPremiumGroup bool
}

// UserTelegramTarget holds only the minimal user identifiers needed for Telegram delivery.
type UserTelegramTarget struct {
	UserID         int64  `gorm:"column:id"`
	TelegramUserID *int64 `gorm:"column:telegram_user_id"`
	TelegramChatID *int64 `gorm:"column:telegram_chat_id"`
}

// UserRepository defines a fully-featured, comprehensive CRUD and query interface for User entities.
type UserRepository interface {
	// Create persists a new user entity in the database.
	Create(ctx context.Context, user *entity.User) error

	// FindByID retrieves a user by their primary key, including avatar relations.
	FindByID(ctx context.Context, id int64) (*entity.User, error)
	FindByIDUnscoped(ctx context.Context, id int64) (*entity.User, error)
	FindByIDs(ctx context.Context, ids []int64) ([]*entity.User, error)
	FindByFriendCode(ctx context.Context, friendCode string) (*entity.User, error)

	// FindByEmail retrieves a user by their email address.
	FindByEmail(ctx context.Context, email string) (*entity.User, error)

	// FindByPhone retrieves a user by their mobile phone number.
	FindByPhone(ctx context.Context, phone string) (*entity.User, error)

	// FindByTelegramChatID retrieves a user by their Telegram chat ID.
	FindByTelegramChatID(ctx context.Context, chatID int64) (*entity.User, error)

	// FindByTelegramUserID retrieves a user by their Telegram user ID.
	FindByTelegramUserID(ctx context.Context, telegramUserID int64) (*entity.User, error)

	// FindTelegramTargetsByIDs retrieves minimal Telegram identifiers for active users matching ids.
	FindTelegramTargetsByIDs(ctx context.Context, ids []int64) ([]UserTelegramTarget, error)

	// FindTelegramTargetsByGroupIDs retrieves minimal Telegram identifiers for active members of the given groups.
	FindTelegramTargetsByGroupIDs(ctx context.Context, groupIDs []int64) ([]UserTelegramTarget, error)

	// FindAllTelegramTargets returns cursor-paginated Telegram targets for active linked users.
	FindAllTelegramTargets(ctx context.Context, afterUserID int64, limit int) ([]UserTelegramTarget, error)

	// FindAll returns a paginated slice of users and the total count.
	FindAll(ctx context.Context, filter UserFilter, limit, offset int) ([]*entity.User, int64, error)
	AdminMemberships(ctx context.Context, userIDs []int64) (map[int64]AdminUserMembership, error)
	UpdateAdminProfile(ctx context.Context, userID int64, name *string, avatarID *int64) error

	// FindByStatus returns users filtered by user status (ACTIVE, INACTIVE).
	FindByStatus(ctx context.Context, status enum.UserStatus, limit, offset int) ([]*entity.User, error)

	// FindByRole returns users filtered by system role (USER, ADMIN).
	FindByRole(ctx context.Context, role enum.UserRole, limit, offset int) ([]*entity.User, error)

	UpdateName(ctx context.Context, userID int64, name string) error
	UpdateProfile(ctx context.Context, userID int64, name string, cardNumber *string, cardVisibility enum.CardVisibility) error
	UpdateEmail(ctx context.Context, userID int64, email string) error
	UpdatePhone(ctx context.Context, userID int64, phone string) error
	RecordLogin(ctx context.Context, id, authVersion int64) error
	CheckAccountSession(ctx context.Context, id, authVersion int64) error
	BlockAccount(ctx context.Context, id int64) (*entity.User, error)
	UpdateStatus(ctx context.Context, userID int64, status enum.UserStatus) error

	// UpdatePassword updates only the password_hash column for the given user.
	UpdatePassword(ctx context.Context, userID int64, passwordHash string) error

	// UpdateRole updates only the system_role column for the given user.
	UpdateRole(ctx context.Context, userID int64, role enum.UserRole) error

	// RegenerateFriendCode replaces the current code with a new short code.
	RegenerateFriendCode(ctx context.Context, userID int64) (string, error)

	// UpdateAvatar updates only the avatar_attachment_id column for the given user.
	UpdateAvatar(ctx context.Context, userID int64, avatarID int64) error

	VerifyIdentifier(ctx context.Context, userID int64, identifier string, kind enum.OTPType) error

	// UpdateWallet adds delta (positive or negative) to user's wallet atomically.
	UpdateWallet(ctx context.Context, userID int64, delta int64) error

	// UpdateTelegramIDs sets telegram_user_id and telegram_chat_id for a user.
	UpdateTelegramIDs(ctx context.Context, userID, telegramUserID, telegramChatID int64) error

	// ClearTelegramIDs removes telegram_user_id and telegram_chat_id from a user.
	ClearTelegramIDs(ctx context.Context, userID int64) error

	// DeleteByID performs a soft delete on a user record.
	DeleteByID(ctx context.Context, id int64) error

	// RestoreByID restores a soft-deleted user.
	RestoreByID(ctx context.Context, id int64) error

	// HardDeleteByID permanently deletes a user record from the database.
	HardDeleteByID(ctx context.Context, id int64) error

	// ExistsByID checks if a user exists by ID.
	ExistsByID(ctx context.Context, id int64) (bool, error)

	// ExistsByEmail checks if an email is already registered.
	ExistsByEmail(ctx context.Context, email string) (bool, error)

	// ExistsByPhone checks if a phone number is already registered.
	ExistsByPhone(ctx context.Context, phone string) (bool, error)

	// Count returns the total number of non-deleted users.
	Count(ctx context.Context) (int64, error)
}
