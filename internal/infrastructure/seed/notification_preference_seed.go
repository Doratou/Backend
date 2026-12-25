package seed

import (
	"context"
	"fmt"
	"log"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type preferenceSeedSpec struct {
	Platform enum.NotificationPlatform
	Event    payload.NotificationEvent
	Enabled  bool
}

type userPreferenceSeedSet struct {
	Label string
	Specs []preferenceSeedSpec
}

func buildNotificationPreferenceSeedSets() (matinSet userPreferenceSeedSet, adminSet userPreferenceSeedSet) {
	matinSet = userPreferenceSeedSet{
		Label: "Matin Admin",
		Specs: []preferenceSeedSpec{
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventChecklistUpdated, Enabled: false},
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventDrawCreated, Enabled: false},
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventPollCreated, Enabled: true},
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventFriendRequestReceived, Enabled: true},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventGroupInviteReceived, Enabled: false},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventAdminReportAnswered, Enabled: false},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventPollCreated, Enabled: true},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventFriendRequestReceived, Enabled: true},
		},
	}

	adminSet = userPreferenceSeedSet{
		Label: "Admin User",
		Specs: []preferenceSeedSpec{
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventPollClosed, Enabled: false},
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventGroupMemberLeft, Enabled: false},
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventHamyarTripSuggestionReady, Enabled: false},
			{Platform: enum.NotificationPlatformWebSocket, Event: payload.NotificationEventAdminReportAnswered, Enabled: true},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventFriendRequestResponded, Enabled: false},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventPollCreated, Enabled: false},
			{Platform: enum.NotificationPlatformTelegram, Event: payload.NotificationEventAdminReportAnswered, Enabled: true},
		},
	}

	return matinSet, adminSet
}

// SeedNotificationPreferences seeds mixed enabled/disabled preference overrides for Matin Admin and Admin User.
// It is idempotent and preserves any overrides already customized for those accounts.
func SeedNotificationPreferences(ctx context.Context, db database.Database, cfg bootstrap.SeedConfig) error {
	if db == nil {
		return nil
	}
	gdb := db.GetGormDB().WithContext(ctx)

	var matin entity.User
	if err := gdb.Where("email = ?", MatinAdminEmail).First(&matin).Error; err != nil && err != gorm.ErrRecordNotFound {
		return fmt.Errorf("lookup Matin Admin (%s): %w", MatinAdminEmail, err)
	}

	var admin entity.User
	if cfg.AdminEmail != "" {
		if err := gdb.Where("email = ?", cfg.AdminEmail).First(&admin).Error; err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("lookup Admin User (%s): %w", cfg.AdminEmail, err)
		}
	}
	if admin.ID == 0 {
		if err := gdb.Where("system_role = ? AND email <> ?", enum.UserRoleAdmin, MatinAdminEmail).Order("id ASC").First(&admin).Error; err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("lookup fallback Admin User: %w", err)
		}
	}

	matinSet, adminSet := buildNotificationPreferenceSeedSets()
	targets := []struct {
		userID int64
		set    userPreferenceSeedSet
	}{
		{userID: matin.ID, set: matinSet},
		{userID: admin.ID, set: adminSet},
	}

	for _, target := range targets {
		if target.userID <= 0 {
			log.Printf("[SEED NOTICE] Skipping notification preferences for %s: user not found", target.set.Label)
			continue
		}
		rows := make([]*entity.UserNotificationPreference, 0, len(target.set.Specs))
		for _, spec := range target.set.Specs {
			if !payload.IsEventToggleableOnPlatform(spec.Platform, spec.Event) {
				return fmt.Errorf("seed notification preference (%s, %s) is not toggleable", spec.Platform, spec.Event)
			}
			rows = append(rows, &entity.UserNotificationPreference{
				UserID:   target.userID,
				Platform: spec.Platform,
				Event:    spec.Event,
				Enabled:  spec.Enabled,
			})
		}
		if err := gdb.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "platform"}, {Name: "event"}},
			DoNothing: true,
		}).Create(&rows).Error; err != nil {
			return fmt.Errorf("seed notification preferences for %s (id=%d): %w", target.set.Label, target.userID, err)
		}
	}

	return nil
}
