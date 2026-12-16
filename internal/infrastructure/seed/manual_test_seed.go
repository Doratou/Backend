package seed

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/Doratou/Backend/pkg/hasher"
	"gorm.io/gorm"
)

const (
	// MatinAdminEmail identifies the Matin Admin seeded test account.
	MatinAdminEmail = "m9652973@gmail.com"
)

type seedUserData struct {
	Name     string
	Email    string
	Phone    string
	Role     enum.UserRole
	Password string
}

// SeedManualTestData populates a rich set of users, groups, and membership relations
// specifically tailored for manual and end-to-end testing of permissions and corner cases.
// It integrates User 1 (Regular User) and User 2 (Admin) across varied group scenarios.
func SeedManualTestData(ctx context.Context, db database.Database, h hasher.Hasher, cfg bootstrap.SeedConfig) error {
	if db == nil {
		return nil
	}
	gdb := db.GetGormDB().WithContext(ctx)

	const defaultTestPassword = "123123"
	pwdHash, err := h.Hash(defaultTestPassword)
	if err != nil {
		return fmt.Errorf("hash test password: %w", err)
	}

	// 1. Resolve User 1 (Regular) and User 2 (Admin) created by the primary seed
	var user1, user2 entity.User
	if cfg.UserEmail != "" {
		_ = gdb.Where("email = ?", cfg.UserEmail).First(&user1).Error
	}
	if user1.ID == 0 && cfg.UserPhone != "" {
		_ = gdb.Where("phone = ?", cfg.UserPhone).First(&user1).Error
	}
	if user1.ID == 0 {
		_ = gdb.Where("system_role = ?", enum.UserRoleUser).Order("id ASC").First(&user1).Error
	}

	if cfg.AdminEmail != "" {
		_ = gdb.Where("email = ?", cfg.AdminEmail).First(&user2).Error
	}
	if user2.ID == 0 && cfg.AdminPhone != "" {
		_ = gdb.Where("phone = ?", cfg.AdminPhone).First(&user2).Error
	}
	if user2.ID == 0 {
		_ = gdb.Where("system_role = ?", enum.UserRoleAdmin).Order("id ASC").First(&user2).Error
	}

	// 2. Seed Rich Auxiliary Users with password 123123123
	tgUserID, tgChatID, tgErr := cfg.ResolveMatinAdminTelegram()
	if tgErr != nil {
		log.Printf("[SEED NOTICE] Skipping Matin Admin Telegram seed: %v", tgErr)
		tgUserID, tgChatID = nil, nil
	}

	testUsers := []seedUserData{
		// Primary persona aliases (for backward compatibility with previous scripts)
		{Name: "Matin Admin", Email: MatinAdminEmail, Phone: "+989970000001", Role: enum.UserRoleAdmin, Password: defaultTestPassword},
		{Name: "Alice Owner", Email: "owner@test.com", Phone: "+989120000001", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "Bob Member", Email: "member@test.com", Phone: "+989120000002", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "Charlie Inactive", Email: "inactive@test.com", Phone: "+989120000003", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "David Outsider", Email: "outsider@test.com", Phone: "+989120000004", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "Sarah Admin", Email: "admin@test.com", Phone: "+989120000005", Role: enum.UserRoleAdmin, Password: defaultTestPassword},

		// Additional realistic community members
		{Name: "Sara Karimi", Email: "sara@test.com", Phone: "+989120000006", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "Reza Mohammadi", Email: "reza@test.com", Phone: "+989120000007", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "Nima Kazemi", Email: "nima@test.com", Phone: "+989120000008", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "Mahsa Roshan", Email: "mahsa@test.com", Phone: "+989120000009", Role: enum.UserRoleUser, Password: defaultTestPassword},
		{Name: "Sina Rahmani", Email: "sina@test.com", Phone: "+989120000010", Role: enum.UserRoleUser, Password: defaultTestPassword},
	}

	userMap := make(map[string]*entity.User)
	for _, u := range testUsers {
		var existing entity.User
		err := gdb.Where("email = ?", u.Email).First(&existing).Error
		if err == nil {
			// Update password hash to 123123123 to guarantee login works effortlessly
			_ = gdb.Model(&existing).Update("password_hash", pwdHash).Error
			if u.Email == MatinAdminEmail {
				if err := applyMatinAdminTelegram(gdb, &existing, tgUserID, tgChatID); err != nil {
					log.Printf("[SEED NOTICE] Matin Admin Telegram sync note: %v", err)
				}
			}
			userMap[u.Email] = &existing
			continue
		}
		if err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("check user %s: %w", u.Email, err)
		}

		email := u.Email
		phone := u.Phone
		newUser := entity.User{
			Name:            u.Name,
			Email:           &email,
			Phone:           &phone,
			PasswordHash:    &pwdHash,
			SystemRole:      u.Role,
			Status:          enum.UserStatusActive,
			IsEmailVerified: true,
			IsPhoneVerified: true,
			Wallet:          500000,
		}
		if u.Email == MatinAdminEmail {
			if tgUserID != nil {
				v := *tgUserID
				newUser.TelegramUserID = &v
			}
			if tgChatID != nil {
				v := *tgChatID
				newUser.TelegramChatID = &v
			}
		}

		if err := gdb.Create(&newUser).Error; err != nil {
			return fmt.Errorf("create user %s: %w", u.Email, err)
		}
		userMap[u.Email] = &newUser
		log.Printf("[SEED TEST] Created auxiliary test user: %s (id=%d, email=%s, telegram_user_id=%s, telegram_chat_id=%s)",
			u.Name, newUser.ID, u.Email, formatOptionalInt64(newUser.TelegramUserID), formatOptionalInt64(newUser.TelegramChatID))
	}

	matin := userMap[MatinAdminEmail]
	alice := userMap["owner@test.com"]
	bob := userMap["member@test.com"]
	charlie := userMap["inactive@test.com"]
	david := userMap["outsider@test.com"]
	sara := userMap["sara@test.com"]
	reza := userMap["reza@test.com"]
	nima := userMap["nima@test.com"]
	mahsa := userMap["mahsa@test.com"]
	sina := userMap["sina@test.com"]
	sarahAdmin := userMap["admin@test.com"]

	// Fallback anchor if User 1 / User 2 are missing in a stripped environment
	var primaryUserID int64 = 1
	if user1.ID != 0 {
		primaryUserID = user1.ID
	} else if alice != nil {
		primaryUserID = alice.ID
	}

	var adminUserID int64 = 2
	if user2.ID != 0 {
		adminUserID = user2.ID
	} else if bob != nil {
		adminUserID = bob.ID
	}

	now := time.Now()
	fixtures := buildManualTestGroupFixtures(manualSeedGroupActors{
		primaryUserID: primaryUserID,
		adminUserID:   adminUserID,
		matinID:       matin.ID,
		sarahAdminID:  sarahAdmin.ID,
		aliceID:       alice.ID,
		bobID:         bob.ID,
		charlieID:     charlie.ID,
		davidID:       david.ID,
		saraID:        sara.ID,
		rezaID:        reza.ID,
		nimaID:        nima.ID,
		mahsaID:       mahsa.ID,
		sinaID:        sina.ID,
	}, now)

	for _, fixture := range fixtures {
		err := gdb.Transaction(func(tx *gorm.DB) error {
			var existing entity.Group
			err := tx.Unscoped().Where("title = ? AND created_by_user_id IN ?", fixture.title, []int64{fixture.owner, fixture.previousOwner}).First(&existing).Error
			if err == nil {
				for _, id := range uniqueMemberIDs(fixture.active...) {
					if err := ensureGroupMemberIfMissing(tx, existing.ID, id, enum.GroupMemberStatusActive, nil); err != nil {
						return err
					}
				}
				return nil
			}
			if err != nil && err != gorm.ErrRecordNotFound {
				return err
			}
			group := entity.Group{Title: fixture.title, Description: &fixture.description, CreatedByUserID: fixture.owner, Status: enum.GroupStatusActive}
			if err := tx.Create(&group).Error; err != nil {
				return err
			}

			memIDs := append([]int64{fixture.owner}, fixture.active...)
			for _, id := range uniqueMemberIDs(memIDs...) {
				if err := upsertGroupMember(tx, group.ID, id, enum.GroupMemberStatusActive, nil); err != nil {
					return err
				}
			}
			for id, leftAt := range fixture.departed {
				if err := upsertGroupMember(tx, group.ID, id, enum.GroupMemberStatusInactive, leftAt); err != nil {
					return err
				}
			}
			if fixture.settling {
				return tx.Model(&group).Update("status", enum.GroupStatusSettling).Error
			}
			return nil
		})
		if err != nil {
			log.Printf("[SEED NOTICE] Demo group %q was skipped: %v", fixture.title, err)
		}
	}
	return nil
}

type manualSeedGroupActors struct {
	primaryUserID int64
	adminUserID   int64
	matinID       int64
	sarahAdminID  int64
	aliceID       int64
	bobID         int64
	charlieID     int64
	davidID       int64
	saraID        int64
	rezaID        int64
	nimaID        int64
	mahsaID       int64
	sinaID        int64
}

type groupFixture struct {
	title, description   string
	owner, previousOwner int64
	active               []int64
	departed             map[int64]*time.Time
	settling             bool
}

func buildManualTestGroupFixtures(actors manualSeedGroupActors, now time.Time) []groupFixture {
	yesterday := now.Add(-24 * time.Hour)
	threeDaysAgo := now.Add(-72 * time.Hour)

	return []groupFixture{
		{
			title: "سفر شمال تابستان ۱۴۰۳", description: "سفر تابستانی شمال ۱۴۰۳ - مدیریت مشترک هزینه‌ها و گالری عکس‌ها (مالک: کاربر ۱)",
			owner: actors.primaryUserID, active: []int64{actors.adminUserID, actors.aliceID, actors.bobID, actors.saraID, actors.rezaID},
			departed: map[int64]*time.Time{actors.charlieID: &yesterday},
		},
		{
			title: "خرج و مخارج همخونه‌ها", description: "خرج و مخارج همخونه‌ها و خریدهای سوپرمارکتی آپارتمان ۵ (مالک: کاربر ۱)",
			owner: actors.davidID, previousOwner: actors.primaryUserID, active: []int64{actors.nimaID},
		},
		{
			title: "صندوقچه شخصی من", description: "صندوقچه و فضای کاملاً شخصی و انفرادی من (مالک: فقط کاربر ۱)",
			owner: actors.charlieID, previousOwner: actors.primaryUserID,
		},
		{
			title: "تیم کوهنوردی توچال", description: "تیم کوهنوردی توچال و دماوند - هماهنگی برنامه‌های هفتگی (مالک: ادمین، کاربر ۱ عضو عادی)",
			owner: actors.adminUserID, active: []int64{actors.bobID, actors.sinaID, actors.mahsaID, actors.matinID},
		},
		{
			title: "برنامه‌ریزی سفر کیش", description: "سفر تفریحی کیش - مدیریت هزینه‌ها، نظرسنجی و اعلان‌های اکیپ (مالک: متین ادمین)",
			owner: actors.matinID, active: []int64{actors.aliceID, actors.bobID, actors.saraID, actors.rezaID, actors.mahsaID},
		},
		{
			title: "کافه و بردگیم آخر هفته", description: "دورهمی هفتگی کافه و بازی‌های رومیزی با عضویت فعال متین ادمین (مالک: آلیس)",
			owner: actors.aliceID, active: []int64{actors.matinID, actors.bobID, actors.saraID, actors.rezaID, actors.sinaID},
		},
		{
			title: "پروژه مشترک دانشگاهی", description: "مستندات و هزینه‌های خرید قطعات پروژه فارغ‌التحصیلی (مالک: آلیس)",
			owner: actors.aliceID, active: []int64{actors.rezaID, actors.nimaID},
		},
		{
			title: "کافه گردی بچه‌های ورودی ۹۸", description: "دورهمی قدیمی دانشگاه (کاربر ۱ قبلاً عضو بوده و ترک کرده است)",
			owner: actors.saraID, previousOwner: actors.bobID, departed: map[int64]*time.Time{actors.primaryUserID: &threeDaysAgo},
		},
		{
			title: "تیم زیرساخت کلود و سرورها", description: "تیم محرمانه زیرساخت کلود و دواپس (کاربر ۱ به این گروه دسترسی ندارد - Outsider)",
			owner: actors.mahsaID, previousOwner: actors.adminUserID, active: []int64{actors.davidID, actors.sinaID},
		},
		{
			title: "هکاتون استارتاپی پاییز ۱۴۰۲", description: "گروه آرشیو و فریز شده پس از پایان مسابقات هکاتون (وضعیت: غیرفعال)",
			owner: actors.sarahAdminID, previousOwner: actors.primaryUserID,
			active: []int64{actors.matinID}, settling: true,
		},
	}
}

func uniqueMemberIDs(ids ...int64) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func createSeedGroupMember(gdb *gorm.DB, groupID, userID int64, status enum.GroupMemberStatus, leftAt *time.Time) error {
	return gdb.Create(&entity.GroupMember{
		GroupID:  groupID,
		UserID:   userID,
		Status:   status,
		JoinedAt: time.Now().Add(-14 * 24 * time.Hour),
		LeftAt:   leftAt,
	}).Error
}

func ensureGroupMemberIfMissing(gdb *gorm.DB, groupID, userID int64, status enum.GroupMemberStatus, leftAt *time.Time) error {
	var count int64
	if err := gdb.Model(&entity.GroupMember{}).Where("group_id = ? AND user_id = ?", groupID, userID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return createSeedGroupMember(gdb, groupID, userID, status, leftAt)
}

func upsertGroupMember(gdb *gorm.DB, groupID, userID int64, status enum.GroupMemberStatus, leftAt *time.Time) error {
	var m entity.GroupMember
	err := gdb.Where("group_id = ? AND user_id = ?", groupID, userID).First(&m).Error
	if err == nil {
		return gdb.Model(&m).Updates(map[string]interface{}{
			"status":  status,
			"left_at": leftAt,
		}).Error
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return err
	}

	return createSeedGroupMember(gdb, groupID, userID, status, leftAt)
}

// SeedMatinAdminTelegram syncs Matin Admin's TelegramUserID and TelegramChatID from SeedConfig (.env).
// It is idempotent and safe to run on startup for both the Web Engine and Telegram Engine.
func SeedMatinAdminTelegram(ctx context.Context, db database.Database, cfg bootstrap.SeedConfig) error {
	if db == nil {
		return nil
	}
	tgUserID, tgChatID, err := cfg.ResolveMatinAdminTelegram()
	if err != nil {
		return err
	}
	if tgUserID == nil && tgChatID == nil {
		return nil
	}

	gdb := db.GetGormDB().WithContext(ctx)
	var user entity.User
	if err := gdb.Where("email = ?", MatinAdminEmail).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			log.Printf("[SEED NOTICE] Matin Admin (%s) not found yet; run Web Engine first to initialize seed users.", MatinAdminEmail)
			return nil
		}
		return fmt.Errorf("lookup Matin Admin (%s): %w", MatinAdminEmail, err)
	}

	return applyMatinAdminTelegram(gdb, &user, tgUserID, tgChatID)
}

func applyMatinAdminTelegram(gdb *gorm.DB, user *entity.User, tgUserID, tgChatID *int64) error {
	updates := buildMatinAdminTelegramUpdates(user, tgUserID, tgChatID)
	if len(updates) == 0 {
		return nil
	}
	if err := gdb.Model(user).Updates(updates).Error; err != nil {
		return fmt.Errorf("update Matin Admin Telegram IDs: %w", err)
	}
	if v, ok := updates["telegram_user_id"].(int64); ok {
		user.TelegramUserID = &v
	}
	if v, ok := updates["telegram_chat_id"].(int64); ok {
		user.TelegramChatID = &v
	}
	log.Printf("[SEED SUCCESS] Synced Telegram IDs for %s (id=%d, telegram_user_id=%s, telegram_chat_id=%s)",
		user.Name, user.ID, formatOptionalInt64(user.TelegramUserID), formatOptionalInt64(user.TelegramChatID))
	return nil
}

func buildMatinAdminTelegramUpdates(user *entity.User, tgUserID, tgChatID *int64) map[string]any {
	if user == nil || (tgUserID == nil && tgChatID == nil) {
		return nil
	}
	updates := make(map[string]any, 2)
	if tgUserID != nil && (user.TelegramUserID == nil || *user.TelegramUserID != *tgUserID) {
		updates["telegram_user_id"] = *tgUserID
	}
	if tgChatID != nil && (user.TelegramChatID == nil || *user.TelegramChatID != *tgChatID) {
		updates["telegram_chat_id"] = *tgChatID
	}
	return updates
}

func formatOptionalInt64(v *int64) string {
	if v == nil {
		return "<unset>"
	}
	return fmt.Sprintf("%d", *v)
}
