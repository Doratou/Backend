package service

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
)

const (
	defaultCronBatchSize            = 100
	defaultPremiumExpiringInterval  = 15 * time.Minute
	defaultPremiumExpiringRatioPct  = 20
	defaultAppReviewInterval        = 1 * time.Hour
	defaultAppReviewMinAge          = 30 * 24 * time.Hour
	defaultDongReminderInterval     = 15 * time.Minute
	defaultDongReminderGracePeriod  = 72 * time.Hour
	defaultDongReminderMinToman     = int64(1000)
	dongSignificantIncreaseMinToman = int64(50000)
)

// CronNotificationConfig configures intervals, thresholds, and links for scheduled notification sweeps.
type CronNotificationConfig struct {
	PremiumExpiringInterval time.Duration
	PremiumExpiringRatioPct int
	AppReviewInterval       time.Duration
	AppReviewMinAge         time.Duration
	AppReviewURL            string
	DongReminderInterval    time.Duration
	DongReminderGracePeriod time.Duration
	DongReminderMinToman    int64
	BatchSize               int
	NowFunc                 func() time.Time
}

// CronNotificationService executes periodic notification jobs safely across application replicas.
type CronNotificationService struct {
	cronRepo domainDB.CronNotificationRepository
	planRepo domainDB.GroupPlanRepository
	groups   domainDB.GroupRepository
	balances domainDB.FinancialReportRepository
	trx      database.TrxManager
	eventPub event.Publisher
	cfg      CronNotificationConfig
}

// NewCronNotificationService creates a CronNotificationService and registers its domain events on eventPub.
func NewCronNotificationService(
	cronRepo domainDB.CronNotificationRepository,
	planRepo domainDB.GroupPlanRepository,
	groups domainDB.GroupRepository,
	balances domainDB.FinancialReportRepository,
	trx database.TrxManager,
	eventPub event.Publisher,
	cfg CronNotificationConfig,
) *CronNotificationService {
	if cfg.PremiumExpiringInterval <= 0 {
		cfg.PremiumExpiringInterval = defaultPremiumExpiringInterval
	}
	if cfg.PremiumExpiringRatioPct <= 0 || cfg.PremiumExpiringRatioPct >= 100 {
		cfg.PremiumExpiringRatioPct = defaultPremiumExpiringRatioPct
	}
	if cfg.AppReviewInterval <= 0 {
		cfg.AppReviewInterval = defaultAppReviewInterval
	}
	if cfg.AppReviewMinAge <= 0 {
		cfg.AppReviewMinAge = defaultAppReviewMinAge
	}
	if cfg.DongReminderInterval <= 0 {
		cfg.DongReminderInterval = defaultDongReminderInterval
	}
	if cfg.DongReminderGracePeriod <= 0 {
		cfg.DongReminderGracePeriod = defaultDongReminderGracePeriod
	}
	if cfg.DongReminderMinToman <= 0 {
		cfg.DongReminderMinToman = defaultDongReminderMinToman
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultCronBatchSize
	}
	if cfg.NowFunc == nil {
		cfg.NowFunc = func() time.Time { return time.Now().UTC() }
	}

	event.Register(
		eventPub,
		event.GroupPremiumExpiring{},
		event.UserAppReviewReminderDue{},
		event.SettlementDongReminderDue{},
	)

	return &CronNotificationService{
		cronRepo: cronRepo,
		planRepo: planRepo,
		groups:   groups,
		balances: balances,
		trx:      trx,
		eventPub: eventPub,
		cfg:      cfg,
	}
}

// Run starts the scheduled cron tickers until ctx is cancelled.
func (s *CronNotificationService) Run(ctx context.Context) {
	premiumTicker := time.NewTicker(s.cfg.PremiumExpiringInterval)
	defer premiumTicker.Stop()
	reviewTicker := time.NewTicker(s.cfg.AppReviewInterval)
	defer reviewTicker.Stop()
	dongTicker := time.NewTicker(s.cfg.DongReminderInterval)
	defer dongTicker.Stop()

	s.runIteration(ctx, "premium_expiring", s.ProcessPremiumExpiring)
	s.runIteration(ctx, "app_review", s.ProcessAppReviewReminders)
	s.runIteration(ctx, "dong_reminder", s.ProcessDongReminders)

	for {
		select {
		case <-ctx.Done():
			return
		case <-premiumTicker.C:
			s.runIteration(ctx, "premium_expiring", s.ProcessPremiumExpiring)
		case <-reviewTicker.C:
			s.runIteration(ctx, "app_review", s.ProcessAppReviewReminders)
		case <-dongTicker.C:
			s.runIteration(ctx, "dong_reminder", s.ProcessDongReminders)
		}
	}
}

func (s *CronNotificationService) runIteration(ctx context.Context, name string, fn func(context.Context) error) {
	if ctx.Err() != nil {
		return
	}
	iterCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	started := time.Now()
	err := fn(iterCtx)
	if ctx.Err() != nil {
		return
	}
	log := domainlogger.FromContext(ctx)
	fields := []domainlogger.Field{domainlogger.String("event", "notification.sweep"),
		domainlogger.String("job", name), domainlogger.Int64("duration_ms", time.Since(started).Milliseconds())}
	if err != nil {
		log.Warn(ctx, "notification sweep failed", append(fields, domainlogger.Error(err))...)
	} else {
		log.Debug(ctx, "notification sweep completed", fields...)
	}
}

// ProcessPremiumExpiring checks active premium groups in their final ratioPct window and notifies all active members once per deadline.
func (s *CronNotificationService) ProcessPremiumExpiring(ctx context.Context) error {
	var cursor int64
	for ctx.Err() == nil {
		now := s.cfg.NowFunc().UTC()
		candidates, err := s.cronRepo.ListPremiumExpiringCandidates(ctx, now, cursor, s.cfg.BatchSize)
		if err != nil {
			return err
		}
		if len(candidates) == 0 {
			return nil
		}
		for _, candidate := range candidates {
			cursor = candidate.GroupID
			if !isWithinExpiringRatio(candidate.PremiumStartedAt, candidate.PremiumUntil, now, s.cfg.PremiumExpiringRatioPct) {
				continue
			}
			if err := s.processPremiumExpiringGroup(ctx, candidate, now); err != nil && ctx.Err() == nil {
				domainlogger.FromContext(ctx).Warn(ctx, "premium expiry reminder failed", domainlogger.String("event", "notification.premium_expiry_failed"), domainlogger.Int64("group_id", candidate.GroupID), domainlogger.Error(err))
			}
		}
	}
	return ctx.Err()
}

func (s *CronNotificationService) processPremiumExpiringGroup(
	ctx context.Context,
	candidate domainDB.PremiumExpiringGroupCandidate,
	now time.Time,
) error {
	var ev *event.GroupPremiumExpiring
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.planRepo.FindGroup(tx, candidate.GroupID, true)
		if errors.Is(err, exception.ErrGroupNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if group.Status != enum.GroupStatusActive || !group.IsPremium || group.PremiumUntil == nil || !group.PremiumUntil.After(now) {
			return nil
		}
		until := group.PremiumUntil.UTC()
		if !isWithinExpiringRatio(candidate.PremiumStartedAt, until, now, s.cfg.PremiumExpiringRatioPct) {
			return nil
		}

		members, err := s.groups.ListActiveMembers(tx, group.ID)
		if err != nil {
			return err
		}
		recipientIDs := make([]int64, 0, len(members))
		for _, m := range members {
			if m.LeftAt != nil || m.Status != enum.GroupMemberStatusActive {
				continue
			}
			if m.User == nil || m.User.Status != enum.UserStatusActive {
				continue
			}
			recipientIDs = append(recipientIDs, m.UserID)
		}
		if len(recipientIDs) == 0 {
			return nil
		}

		claimKey := fmt.Sprintf("until:%d", until.Unix())
		claimed, err := s.cronRepo.ClaimNotification(
			tx,
			enum.NotificationCronClaimGroupPremiumExpiring,
			group.ID,
			0,
			claimKey,
			now,
		)
		if err != nil || !claimed {
			return err
		}

		remainingHours := max(int64(until.Sub(now)/time.Hour), 1)
		if until.Sub(now) <= 0 {
			remainingHours = 0
		}
		remainingDays := premiumDaysBetween(now, until)
		totalDays := premiumDaysBetween(candidate.PremiumStartedAt, until)

		ev = &event.GroupPremiumExpiring{
			BaseEvent:        event.BaseEvent{At: now},
			GroupID:          group.ID,
			GroupTitle:       group.Title,
			OwnerUserID:      group.CreatedByUserID,
			RecipientUserIDs: recipientIDs,
			PremiumStartedAt: candidate.PremiumStartedAt.UTC(),
			PremiumUntil:     until,
			RemainingHours:   remainingHours,
			RemainingDays:    remainingDays,
			TotalDays:        totalDays,
		}
		return nil
	})
	if err != nil || ev == nil {
		return err
	}
	return event.Publish(ctx, s.eventPub, *ev)
}

func isWithinExpiringRatio(startedAt, until, now time.Time, ratioPct int) bool {
	if ratioPct <= 0 || ratioPct >= 100 || !until.After(now) || !until.After(startedAt) {
		return false
	}
	totalMicro := until.UTC().UnixMicro() - startedAt.UTC().UnixMicro()
	remMicro := until.UTC().UnixMicro() - now.UTC().UnixMicro()
	if totalMicro <= 0 || remMicro <= 0 {
		return false
	}
	lhs := new(big.Int).Mul(big.NewInt(remMicro), big.NewInt(100))
	rhs := new(big.Int).Mul(big.NewInt(totalMicro), big.NewInt(int64(ratioPct)))
	return lhs.Cmp(rhs) <= 0
}

// ProcessAppReviewReminders checks active users registered >= minAge and claims a once-in-a-lifetime review prompt.
func (s *CronNotificationService) ProcessAppReviewReminders(ctx context.Context) error {
	var cursor int64
	for ctx.Err() == nil {
		now := s.cfg.NowFunc().UTC()
		cutoff := now.Add(-s.cfg.AppReviewMinAge)
		users, err := s.cronRepo.ListUsersEligibleForAppReview(ctx, cutoff, cursor, s.cfg.BatchSize)
		if err != nil {
			return err
		}
		if len(users) == 0 {
			return nil
		}
		for _, user := range users {
			cursor = user.ID
			if user.Status != enum.UserStatusActive || user.CreatedAt.After(cutoff) {
				continue
			}
			if err := s.processAppReviewUser(ctx, user, now); err != nil && ctx.Err() == nil {
				domainlogger.FromContext(ctx).Warn(ctx, "app review reminder failed", domainlogger.String("event", "notification.app_review_failed"), domainlogger.Int64("user_id", user.ID), domainlogger.Error(err))
			}
		}
	}
	return ctx.Err()
}

func (s *CronNotificationService) processAppReviewUser(ctx context.Context, user *entity.User, now time.Time) error {
	var ev *event.UserAppReviewReminderDue
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		claimed, err := s.cronRepo.ClaimNotification(
			tx,
			enum.NotificationCronClaimUserAppReview30D,
			0,
			user.ID,
			"once",
			now,
		)
		if err != nil || !claimed {
			return err
		}
		regDays := max(int64(now.Sub(user.CreatedAt)/(24*time.Hour)), 30)
		ev = &event.UserAppReviewReminderDue{
			BaseEvent:      event.BaseEvent{At: now},
			UserID:         user.ID,
			UserName:       user.Name,
			RegisteredDays: regDays,
			RegisteredAt:   user.CreatedAt.UTC(),
			ReviewURL:      s.cfg.AppReviewURL,
		}
		return nil
	})
	if err != nil || ev == nil {
		return err
	}
	return event.Publish(ctx, s.eventPub, *ev)
}

// ProcessDongReminders evaluates unpaid peer-to-peer debts in active groups using simplified settlement transfers and backoff state.
func (s *CronNotificationService) ProcessDongReminders(ctx context.Context) error {
	var cursor int64
	for ctx.Err() == nil {
		now := s.cfg.NowFunc().UTC()
		ids, err := s.cronRepo.ListActiveDebtGroups(ctx, cursor, s.cfg.BatchSize)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			cursor = id
			if err := s.processGroupDongReminders(ctx, id, now); err != nil && ctx.Err() == nil {
				domainlogger.FromContext(ctx).Warn(ctx, "debt reminder failed", domainlogger.String("event", "notification.debt_reminder_failed"), domainlogger.Int64("group_id", id), domainlogger.Error(err))
			}
		}
	}
	return ctx.Err()
}

type dongTarget struct {
	debtorUserID   int64
	creditorUserID int64
	creditorName   string
	amountToman    int64
	activityAt     time.Time
}

func (s *CronNotificationService) processGroupDongReminders(ctx context.Context, groupID int64, now time.Time) error {
	var dueEvents []event.SettlementDongReminderDue
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.planRepo.FindGroup(tx, groupID, true)
		if errors.Is(err, exception.ErrGroupNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if group.Status != enum.GroupStatusActive || groupTransitionDue(group, now) {
			return nil
		}

		ledger, err := loadFinancialLedger(tx, s.balances, groupID)
		if err != nil {
			return err
		}
		positions, err := ledger.Positions()
		if err != nil {
			return financialCalculationError(err)
		}

		solverCtx, cancel := context.WithTimeout(tx, settlementOptimizationTimeout)
		edges, _, err := finance.SettlementTransfers(solverCtx, positions)
		cancel()
		if err != nil {
			return financialCalculationError(err)
		}

		members, err := s.groups.ListActiveMembers(tx, groupID)
		if err != nil {
			return err
		}
		memberByID := make(map[int64]entity.GroupMember, len(members))
		for _, m := range members {
			if m.LeftAt != nil || m.Status != enum.GroupMemberStatusActive || m.User == nil || m.User.Status != enum.UserStatusActive {
				continue
			}
			memberByID[m.ID] = m
		}

		pending, err := s.planRepo.PendingSettlementTotals(tx, groupID)
		if err != nil {
			return err
		}
		latestActivity, err := s.cronRepo.LatestDebtorActivityAt(tx, groupID)
		if err != nil {
			return err
		}

		debtorRemainingNet := make(map[int64]int64, len(positions))
		for _, p := range positions {
			if p.NetToman < 0 {
				debtorRemainingNet[p.MemberID] = -p.NetToman
			}
		}

		type memberPair struct{ from, to int64 }
		pendingByPair := make(map[memberPair]int64, len(pending))
		for _, p := range pending {
			pendingByPair[memberPair{p.FromMemberID, p.ToMemberID}] += p.AmountToman
			debtorRemainingNet[p.FromMemberID] = max(debtorRemainingNet[p.FromMemberID]-p.AmountToman, 0)
		}

		targets := make(map[domainDB.DongReminderPair]dongTarget)
		activePairs := make([]domainDB.DongReminderPair, 0, len(edges))
		for _, edge := range edges {
			debtor, okFrom := memberByID[edge.FromMemberID]
			creditor, okTo := memberByID[edge.ToMemberID]
			if !okFrom || !okTo || debtor.UserID == creditor.UserID {
				continue
			}

			edgeDue := max(edge.AmountToman-pendingByPair[memberPair{edge.FromMemberID, edge.ToMemberID}], 0)
			netCap := debtorRemainingNet[edge.FromMemberID]
			amount := min(edgeDue, netCap)
			if amount < s.cfg.DongReminderMinToman {
				continue
			}
			debtorRemainingNet[edge.FromMemberID] = netCap - amount

			pair := domainDB.DongReminderPair{
				DebtorUserID:   debtor.UserID,
				CreditorUserID: creditor.UserID,
			}
			activityAt := latestActivity[edge.FromMemberID]
			if activityAt.IsZero() || activityAt.After(now) {
				activityAt = now
			}
			targets[pair] = dongTarget{
				debtorUserID:   debtor.UserID,
				creditorUserID: creditor.UserID,
				creditorName:   creditor.User.Name,
				amountToman:    amount,
				activityAt:     activityAt.UTC(),
			}
			activePairs = append(activePairs, pair)
		}

		existingStates, err := s.cronRepo.ListDongReminderStates(tx, groupID, true)
		if err != nil {
			return err
		}
		if err := s.cronRepo.DeleteResolvedDongReminderStates(tx, groupID, activePairs); err != nil {
			return err
		}
		if len(targets) == 0 {
			return nil
		}

		stateByPair := make(map[domainDB.DongReminderPair]entity.SettlementDongReminderState, len(existingStates))
		for _, st := range existingStates {
			stateByPair[domainDB.DongReminderPair{
				DebtorUserID:   st.DebtorUserID,
				CreditorUserID: st.CreditorUserID,
			}] = st
		}

		upserts := make([]entity.SettlementDongReminderState, 0, len(targets))
		for _, pair := range activePairs {
			target := targets[pair]
			graceDue := target.activityAt.Add(s.cfg.DongReminderGracePeriod)

			prev, exists := stateByPair[pair]
			if !exists {
				nextState := entity.SettlementDongReminderState{
					GroupID:         groupID,
					DebtorUserID:    pair.DebtorUserID,
					CreditorUserID:  pair.CreditorUserID,
					Status:          enum.DongReminderStatusActive,
					LastAmountToman: target.amountToman,
					ReminderCount:   0,
					FirstObservedAt: target.activityAt,
					NextDueAt:       &graceDue,
				}
				if !graceDue.After(now) {
					nextCount, nextStatus, nextDue := advanceDongBackoff(0, now)
					nextState.Status = nextStatus
					nextState.ReminderCount = nextCount
					nextState.LastSentAt = &now
					nextState.NextDueAt = nextDue
					dueEvents = append(dueEvents, event.SettlementDongReminderDue{
						BaseEvent:     event.BaseEvent{At: now},
						GroupID:       group.ID,
						GroupTitle:    group.Title,
						DebtorUserID:  pair.DebtorUserID,
						CreditorID:    pair.CreditorUserID,
						CreditorName:  target.creditorName,
						AmountToman:   target.amountToman,
						ReminderCount: nextCount,
						DeadlineAt:    group.PremiumUntil,
					})
				}
				upserts = append(upserts, nextState)
				continue
			}

			nextState := prev
			nextState.LastAmountToman = target.amountToman

			if prev.Status == enum.DongReminderStatusExhausted {
				if isSignificantDebtIncrease(prev.LastAmountToman, target.amountToman) {
					nextState.Status = enum.DongReminderStatusActive
					nextState.ReminderCount = 0
					nextState.FirstObservedAt = target.activityAt
					nextState.NextDueAt = &graceDue
				}
				upserts = append(upserts, nextState)
				continue
			}

			if prev.NextDueAt == nil {
				nextState.NextDueAt = &graceDue
				upserts = append(upserts, nextState)
				continue
			}

			effectiveDue := *prev.NextDueAt
			if graceDue.After(effectiveDue) {
				effectiveDue = graceDue
			}
			if effectiveDue.After(now) {
				nextState.NextDueAt = &effectiveDue
				upserts = append(upserts, nextState)
				continue
			}

			nextCount, nextStatus, nextDue := advanceDongBackoff(prev.ReminderCount, now)
			nextState.Status = nextStatus
			nextState.ReminderCount = nextCount
			nextState.LastSentAt = &now
			nextState.NextDueAt = nextDue
			upserts = append(upserts, nextState)

			dueEvents = append(dueEvents, event.SettlementDongReminderDue{
				BaseEvent:     event.BaseEvent{At: now},
				GroupID:       group.ID,
				GroupTitle:    group.Title,
				DebtorUserID:  pair.DebtorUserID,
				CreditorID:    pair.CreditorUserID,
				CreditorName:  target.creditorName,
				AmountToman:   target.amountToman,
				ReminderCount: nextCount,
				DeadlineAt:    group.PremiumUntil,
			})
		}

		return s.cronRepo.UpsertDongReminderStates(tx, upserts)
	})
	if err != nil {
		return err
	}
	for _, ev := range dueEvents {
		if err := event.Publish(ctx, s.eventPub, ev); err != nil {
			return err
		}
	}
	return nil
}

func advanceDongBackoff(currentCount int, now time.Time) (int, enum.DongReminderStatus, *time.Time) {
	nextCount := currentCount + 1
	var delay time.Duration
	switch nextCount {
	case 1:
		delay = 4 * 24 * time.Hour // Day 3 -> Day 7
	case 2:
		delay = 7 * 24 * time.Hour // Day 7 -> Day 14
	case 3:
		delay = 14 * 24 * time.Hour // Day 14 -> Day 28
	default:
		return nextCount, enum.DongReminderStatusExhausted, nil
	}
	nextDue := now.Add(delay)
	return nextCount, enum.DongReminderStatusActive, &nextDue
}

func isSignificantDebtIncrease(previousToman, currentToman int64) bool {
	if currentToman <= previousToman {
		return false
	}
	delta := currentToman - previousToman
	threshold := max(previousToman/5, dongSignificantIncreaseMinToman)
	return delta >= threshold
}
