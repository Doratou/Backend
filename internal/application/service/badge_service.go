package service

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domain_db "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
)

type badgeService struct {
	badgeRepo      domain_db.BadgeRepository
	userRepo       domain_db.UserRepository
	groupRepo      domain_db.GroupRepository
	dbTrx          database.TrxManager
	attachmentURLs adapter.AttachmentURLResolver
	eventPub       event.Publisher
	log            domainlogger.Logger
}

// NewBadgeService creates a BadgeService and registers BadgeTierUpgraded on eventPub.
func NewBadgeService(
	badgeRepo domain_db.BadgeRepository,
	userRepo domain_db.UserRepository,
	groupRepo domain_db.GroupRepository,
	dbTrx database.TrxManager,
	attachmentURLs adapter.AttachmentURLResolver,
	eventPub event.Publisher,
	log domainlogger.Logger,
) adapter.BadgeService {
	event.Register(eventPub, event.BadgeTierUpgraded{})
	return &badgeService{
		badgeRepo:      badgeRepo,
		userRepo:       userRepo,
		groupRepo:      groupRepo,
		dbTrx:          dbTrx,
		attachmentURLs: attachmentURLs,
		eventPub:       eventPub,
		log:            domainlogger.OrNop(log).With(domainlogger.String("component", "badge.service")),
	}
}

// RecordProgress records an idempotent source event, upgrades the user's tier atomically,
// and emits BadgeTierUpgraded strictly post-commit when a higher tier is achieved.
func (s *badgeService) RecordProgress(
	ctx context.Context,
	userID int64,
	badgeKey enum.BadgeKey,
	sourceType enum.BadgeSourceType,
	sourceID int64,
) error {
	result, err := s.badgeRepo.RecordProgress(ctx, userID, badgeKey, sourceType, sourceID)
	if err != nil {
		return err
	}
	if !result.Recorded || !result.Upgraded {
		return nil
	}

	return event.Publish(ctx, s.eventPub, event.BadgeTierUpgraded{
		BaseEvent:     event.BaseEvent{At: result.UpgradedAt},
		UserID:        result.UserID,
		BadgeKey:      result.BadgeKey,
		OldTier:       result.OldTier,
		NewTier:       result.NewTier,
		ProgressCount: result.ProgressCount,
	})
}

// HandleGroupClosed records permanent closure badges (GROUP_REGULAR, GROUP_MANAGER)
// and computes & saves per-group closing awards for the closed group.
func (s *badgeService) HandleGroupClosed(ctx context.Context, ev event.GroupClosed) error {
	if ev.GroupID <= 0 {
		return nil
	}

	var errs []error
	seenUsers := make(map[int64]struct{}, len(ev.MemberUserIDs))
	for _, memberUserID := range ev.MemberUserIDs {
		if memberUserID <= 0 {
			continue
		}
		if _, dup := seenUsers[memberUserID]; dup {
			continue
		}
		seenUsers[memberUserID] = struct{}{}
		if err := s.RecordProgress(ctx, memberUserID, enum.BadgeKeyGroupRegular, enum.BadgeSourceTypeGroup, ev.GroupID); err != nil {
			errs = append(errs, err)
		}
	}

	if ev.OwnerUserID > 0 {
		if err := s.RecordProgress(ctx, ev.OwnerUserID, enum.BadgeKeyGroupManager, enum.BadgeSourceTypeGroup, ev.GroupID); err != nil {
			errs = append(errs, err)
		}
	}

	if _, err := s.computeAndSaveGroupAwards(ctx, ev.GroupID); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

func (s *badgeService) GetCatalog(ctx context.Context, callerUserID int64) (*dto.BadgeCatalogResponse, error) {
	if _, err := s.activeCaller(ctx, callerUserID); err != nil {
		return nil, err
	}

	badgeDefs := entity.BadgeCatalogDefinitions()
	badges := make([]dto.BadgeCatalogItemResponse, 0, len(badgeDefs))
	for _, def := range badgeDefs {
		badges = append(badges, dto.BadgeCatalogItemResponse{
			Key:        def.Key,
			TitleFA:    def.TitleFA,
			CriteriaFA: def.CriteriaFA,
			Thresholds: dto.BadgeThresholdsDTO{
				Bronze:  def.Thresholds.Bronze,
				Silver:  def.Thresholds.Silver,
				Gold:    def.Thresholds.Gold,
				Diamond: def.Thresholds.Diamond,
			},
		})
	}

	awardDefs := entity.GroupAwardCatalogDefinitions()
	awards := make([]dto.GroupAwardCatalogItemResponse, 0, len(awardDefs))
	for _, def := range awardDefs {
		awards = append(awards, dto.GroupAwardCatalogItemResponse{
			Key:                  def.Key,
			TitleFA:              def.TitleFA,
			CriteriaFA:           def.CriteriaFA,
			MinimumEligibilityFA: def.MinimumEligibilityFA,
		})
	}

	return &dto.BadgeCatalogResponse{
		Badges:      badges,
		GroupAwards: awards,
	}, nil
}

func (s *badgeService) GetMyBadges(ctx context.Context, callerUserID int64) (*dto.UserBadgesResponse, error) {
	if _, err := s.activeCaller(ctx, callerUserID); err != nil {
		return nil, err
	}
	return s.badgesForUser(ctx, callerUserID)
}

func (s *badgeService) GetUserBadges(ctx context.Context, callerUserID, targetUserID int64) (*dto.UserBadgesResponse, error) {
	if targetUserID <= 0 {
		return nil, exception.ErrBadRequest
	}
	if _, err := s.activeCaller(ctx, callerUserID); err != nil {
		return nil, err
	}
	target, err := s.userRepo.FindByID(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	if target.Status != enum.UserStatusActive {
		return nil, exception.ErrUserNotFound
	}
	return s.badgesForUser(ctx, targetUserID)
}

func (s *badgeService) GetGroupAwards(ctx context.Context, callerUserID, groupID int64) (*dto.GroupAwardsResponse, error) {
	if callerUserID <= 0 || groupID <= 0 {
		return nil, exception.ErrBadRequest
	}
	caller, err := s.activeCaller(ctx, callerUserID)
	if err != nil {
		return nil, err
	}

	group, _, err := s.groupRepo.FindByID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if groupadmin.Allows(ctx, callerUserID, groupID, groupadmin.Read) {
		if caller.SystemRole != enum.UserRoleAdmin {
			return nil, exception.ErrForbiddenRole
		}
	} else if groupadmin.IsScoped(ctx) {
		return nil, exception.ErrForbiddenRole
	} else {
		isMember, err := s.groupRepo.IsActiveMember(ctx, groupID, callerUserID)
		if err != nil {
			return nil, err
		}
		if !isMember {
			return nil, exception.ErrGroupForbidden
		}
	}

	if group.Status != enum.GroupStatusClosed {
		return nil, exception.ErrGroupAwardsNotClosed
	}

	rows, err := s.badgeRepo.ListGroupAwards(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if _, err := s.computeAndSaveGroupAwards(ctx, groupID); err != nil {
			return nil, err
		}
		rows, err = s.badgeRepo.ListGroupAwards(ctx, groupID)
		if err != nil {
			return nil, err
		}
	}

	urls := map[int64]string{}
	if s.attachmentURLs != nil && len(rows) > 0 {
		idSet := make(map[int64]struct{}, len(rows))
		attachmentIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			if row.AvatarAttachmentID == nil || *row.AvatarAttachmentID <= 0 {
				continue
			}
			id := *row.AvatarAttachmentID
			if _, seen := idSet[id]; !seen {
				idSet[id] = struct{}{}
				attachmentIDs = append(attachmentIDs, id)
			}
		}
		if len(attachmentIDs) > 0 {
			resolved, err := s.attachmentURLs.ResolveAccessURLs(ctx, callerUserID, attachmentIDs)
			if err != nil {
				s.log.Warn(ctx, "failed to resolve award winner avatar URLs", domainlogger.Int64("group_id", groupID), domainlogger.Error(err))
			} else if resolved != nil {
				urls = resolved
			}
		}
	}

	awards := make([]dto.GroupAwardWinnerResponse, 0, len(rows))
	for _, row := range rows {
		def, _ := entity.FindGroupAwardDefinition(row.Award.AwardKey)
		var avatarURL *string
		if row.AvatarAttachmentID != nil {
			if raw := urls[*row.AvatarAttachmentID]; raw != "" {
				u := raw
				avatarURL = &u
			}
		}
		awards = append(awards, dto.GroupAwardWinnerResponse{
			AwardKey:           row.Award.AwardKey,
			TitleFA:            def.TitleFA,
			CriteriaFA:         def.CriteriaFA,
			MemberID:           row.Award.MemberID,
			UserID:             row.Award.UserID,
			Name:               row.UserName,
			AvatarAttachmentID: row.AvatarAttachmentID,
			AvatarURL:          avatarURL,
			MetricValue:        row.Award.MetricValue,
			AwardedAt:          row.Award.AwardedAt,
		})
	}

	return &dto.GroupAwardsResponse{
		GroupID:    group.ID,
		GroupTitle: group.Title,
		ClosedAt:   group.ClosedAt,
		Awards:     awards,
	}, nil
}

func (s *badgeService) computeAndSaveGroupAwards(ctx context.Context, groupID int64) ([]entity.GroupAward, error) {
	var saved []entity.GroupAward
	err := s.dbTrx.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := s.badgeRepo.AcquireGroupAwardsLock(txCtx, groupID); err != nil {
			return err
		}
		existing, err := s.badgeRepo.ListGroupAwards(txCtx, groupID)
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			saved = make([]entity.GroupAward, 0, len(existing))
			for _, row := range existing {
				saved = append(saved, row.Award)
			}
			return nil
		}

		input, err := s.badgeRepo.LoadGroupAwardCalculationInput(txCtx, groupID)
		if err != nil {
			return err
		}
		awards, err := evaluateGroupAwards(input, time.Now().UTC())
		if err != nil {
			return err
		}
		if len(awards) == 0 {
			return nil
		}
		if err := s.badgeRepo.SaveGroupAwards(txCtx, awards); err != nil {
			return err
		}
		saved = awards
		return nil
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (s *badgeService) badgesForUser(ctx context.Context, userID int64) (*dto.UserBadgesResponse, error) {
	stored, err := s.badgeRepo.ListUserBadges(ctx, userID)
	if err != nil {
		return nil, err
	}
	byKey := make(map[enum.BadgeKey]entity.UserBadge, len(stored))
	for _, b := range stored {
		byKey[b.BadgeKey] = b
	}

	defs := entity.BadgeCatalogDefinitions()
	items := make([]dto.UserBadgeProgressResponse, 0, len(defs))
	earnedCount := 0
	for _, def := range defs {
		progressCount := int64(0)
		currentTier := enum.BadgeTierNone
		var firstEarnedAt, tierUpgradedAt, updatedAt *time.Time
		if existing, ok := byKey[def.Key]; ok {
			progressCount = existing.ProgressCount
			currentTier = existing.CurrentTier
			if currentTier.Rank() == 0 {
				currentTier = entity.EvaluateBadgeTier(def.Key, progressCount)
			}
			firstEarnedAt = existing.FirstEarnedAt
			tierUpgradedAt = existing.TierUpgradedAt
			u := existing.UpdatedAt
			updatedAt = &u
		}
		if currentTier != enum.BadgeTierNone {
			earnedCount++
		}

		var nextTierPtr *enum.BadgeTier
		var nextThresholdPtr *int64
		remaining := int64(0)
		percent := 100.0
		if nextTier, threshold, hasNext := entity.NextBadgeTier(def.Key, currentTier); hasNext {
			t := nextTier
			th := threshold
			nextTierPtr = &t
			nextThresholdPtr = &th
			if threshold > progressCount {
				remaining = threshold - progressCount
			}
			if threshold > 0 {
				pct := math.Round((float64(progressCount)/float64(threshold))*10000) / 100
				if pct < 0 {
					pct = 0
				} else if pct > 100 {
					pct = 100
				}
				percent = pct
			}
		}

		items = append(items, dto.UserBadgeProgressResponse{
			BadgeKey:      def.Key,
			TitleFA:       def.TitleFA,
			CriteriaFA:    def.CriteriaFA,
			CurrentTier:   currentTier,
			ProgressCount: progressCount,
			Thresholds: dto.BadgeThresholdsDTO{
				Bronze:  def.Thresholds.Bronze,
				Silver:  def.Thresholds.Silver,
				Gold:    def.Thresholds.Gold,
				Diamond: def.Thresholds.Diamond,
			},
			NextTier:        nextTierPtr,
			NextThreshold:   nextThresholdPtr,
			RemainingToNext: remaining,
			ProgressPercent: percent,
			FirstEarnedAt:   firstEarnedAt,
			TierUpgradedAt:  tierUpgradedAt,
			UpdatedAt:       updatedAt,
		})
	}

	return &dto.UserBadgesResponse{
		UserID:      userID,
		EarnedCount: earnedCount,
		TotalCount:  len(defs),
		Badges:      items,
	}, nil
}

func (s *badgeService) activeCaller(ctx context.Context, userID int64) (*entity.User, error) {
	if userID <= 0 {
		return nil, exception.ErrBadRequest
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Status != enum.UserStatusActive {
		return nil, exception.ErrUserInactive
	}
	return user, nil
}
