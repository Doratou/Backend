package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
)

func settlementDeadlinePassed(group *entity.Group, now time.Time) bool {
	return group.Status == enum.GroupStatusSettling && group.SettlementDeadlineAt != nil && !group.SettlementDeadlineAt.After(now)
}

func (s *GroupPlanService) expirePremium(ctx context.Context, group *entity.Group, now time.Time) error {
	if !group.PremiumExpiredAt(now) {
		return nil
	}
	group.IsPremium = false
	group.PremiumUntil = nil
	group.PremiumMemberLimit = 0
	group.HamyarUsesRemaining = 0
	group.PlanVersion++
	return s.repo.UpdatePremium(ctx, group)
}

func (s *GroupPlanService) Advance(ctx context.Context, groupID int64) error {
	return s.advance(ctx, groupID, false)
}

func (s *GroupPlanService) advance(ctx context.Context, groupID int64, includePreviouslyClosed bool) error {
	group, err := s.repo.FindGroup(ctx, groupID, false)
	if errors.Is(err, exception.ErrGroupNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	now := time.Now()
	if !(group.PremiumExpiredAt(now) || settlementDeadlinePassed(group, now) || includePreviouslyClosed && group.Status == enum.GroupStatusClosed) {
		return nil
	}
	return s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.repo.FindGroup(tx, groupID, true)
		if errors.Is(err, exception.ErrGroupNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := s.expirePremium(tx, group, now); err != nil {
			return err
		}
		if includePreviouslyClosed && group.Status == enum.GroupStatusClosed {
			snapshot, err := s.repo.FindSettlementSnapshot(tx, groupID)
			if err != nil || snapshot != nil {
				return err
			}
			return s.saveSettlementSnapshot(tx, groupID)
		}
		if settlementDeadlinePassed(group, now) {
			return s.closeGroup(tx, groupID)
		}
		return nil
	})
}

func (s *GroupPlanService) changeStatus(ctx context.Context, userID, groupID int64, role enum.UserRole, status enum.GroupStatus, closeIfSettled bool) error {
	return s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.repo.FindGroup(tx, groupID, true)
		if err != nil {
			return err
		}
		if role != enum.UserRoleAdmin && group.CreatedByUserID != userID {
			return exception.ErrGroupForbidden
		}
		if err := s.expirePremium(tx, group, time.Now()); err != nil {
			return err
		}
		if group.Status != status {
			if status == enum.GroupStatusClosed {
				if group.Status == enum.GroupStatusActive {
					if err := s.groups.SetStatus(tx, groupID, enum.GroupStatusSettling); err != nil {
						return err
					}
				}
				return s.closeGroup(tx, groupID)
			}
			if err := s.groups.SetStatus(tx, groupID, status); err != nil {
				return err
			}
			group.Status = status
		}
		if closeIfSettled {
			return s.closeGroupIfSettled(tx, group)
		}
		return nil
	})
}

func (s *GroupPlanService) closeGroupIfSettled(ctx context.Context, group *entity.Group) error {
	if group.Status != enum.GroupStatusSettling {
		return nil
	}
	groupID := group.ID
	pending, err := s.repo.HasPendingSettlements(ctx, groupID)
	if err != nil || pending {
		return err
	}
	ledger, err := loadFinancialLedger(ctx, s.balances, groupID)
	if err != nil {
		return err
	}
	positions, err := ledger.Positions()
	if err != nil {
		return financialCalculationError(err)
	}
	for _, position := range positions {
		if position.NetToman != 0 {
			return nil
		}
	}
	if err := s.groups.SetStatus(ctx, groupID, enum.GroupStatusClosed); err != nil {
		return err
	}
	if err := s.saveSettlementPositions(ctx, groupID, ledger, positions); err != nil {
		return err
	}
	group.Status = enum.GroupStatusClosed
	return nil
}

func (s *GroupPlanService) closeGroup(ctx context.Context, groupID int64) error {
	if err := s.repo.CancelPendingSettlements(ctx, groupID, time.Now().UTC()); err != nil {
		return err
	}
	if err := s.groups.SetStatus(ctx, groupID, enum.GroupStatusClosed); err != nil {
		return err
	}
	return s.saveSettlementSnapshot(ctx, groupID)
}

func (s *GroupPlanService) saveSettlementSnapshot(ctx context.Context, groupID int64) error {
	ledger, err := loadFinancialLedger(ctx, s.balances, groupID)
	if err != nil {
		return err
	}
	positions, err := ledger.Positions()
	if err != nil {
		return financialCalculationError(err)
	}
	return s.saveSettlementPositions(ctx, groupID, ledger, positions)
}

func (s *GroupPlanService) saveSettlementPositions(ctx context.Context, groupID int64, ledger *finance.Ledger, positions []finance.Position) error {
	solverCtx, cancel := context.WithTimeout(ctx, settlementOptimizationTimeout)
	defer cancel()
	edges, optimal, err := finance.SettlementTransfers(solverCtx, positions)
	if err != nil {
		return financialCalculationError(err)
	}
	return s.repo.SaveSettlementSnapshot(ctx, &entity.GroupSettlementSnapshot{
		GroupID: groupID, Positions: positions, Edges: edges, BalanceRevision: ledger.Revision(), IsOptimal: optimal,
	})
}

func (s *GroupPlanService) RunLifecycle(ctx context.Context, notifications adapter.NotificationService, uploads adapter.AttachmentService) {
	lifecycle := time.NewTicker(30 * time.Second)
	defer lifecycle.Stop()
	reminders := time.NewTicker(15 * time.Minute)
	defer reminders.Stop()
	s.processDueGroups(ctx)
	s.processSettledGroups(ctx)
	s.processReminders(ctx, notifications)
	for {
		select {
		case <-ctx.Done():
			return
		case <-lifecycle.C:
			s.processDueGroups(ctx)
			if err := uploads.CleanupExpiredUploads(ctx); err != nil && ctx.Err() == nil {
				log.Printf("clean up expired uploads: %v", err)
			}
		case <-reminders.C:
			s.processSettledGroups(ctx)
			s.processReminders(ctx, notifications)
		}
	}
}

func (s *GroupPlanService) processDueGroups(ctx context.Context) {
	ids, err := s.repo.DueGroups(ctx, 100)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("list due groups: %v", err)
		}
		return
	}
	for _, id := range ids {
		if err := s.advance(ctx, id, true); err != nil && ctx.Err() == nil {
			log.Printf("advance lifecycle for group %d: %v", id, err)
		}
	}
}

func (s *GroupPlanService) processSettledGroups(ctx context.Context) {
	var cursor int64
	for ctx.Err() == nil {
		ids, err := s.repo.SettlingGroupsWithoutPending(ctx, cursor, 100)
		if err != nil {
			log.Printf("list settling groups without pending payments: %v", err)
			return
		}
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
				group, err := s.repo.FindGroup(tx, id, true)
				if errors.Is(err, exception.ErrGroupNotFound) {
					return nil
				}
				if err != nil {
					return err
				}
				return s.closeGroupIfSettled(tx, group)
			})
			if err != nil && ctx.Err() == nil {
				log.Printf("close settled group %d: %v", id, err)
			}
		}
		cursor = ids[len(ids)-1]
	}
}

func (s *GroupPlanService) processReminders(ctx context.Context, notifications adapter.NotificationService) {
	var cursor int64
	for ctx.Err() == nil {
		ids, err := s.repo.DebtReminderGroups(ctx, cursor, 100)
		if err != nil {
			log.Printf("list groups for debt reminders: %v", err)
			return
		}
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			if err := s.sendGroupReminders(ctx, notifications, id); err != nil && ctx.Err() == nil {
				log.Printf("send debt reminders for group %d: %v", id, err)
			}
		}
		cursor = ids[len(ids)-1]
	}
}

func reminderKey(group *entity.Group, now time.Time) string {
	if settlementDeadlinePassed(group, now) {
		return ""
	}
	if group.Status == enum.GroupStatusActive {
		return fmt.Sprintf("active-week-%d", now.Sub(group.CreatedAt)/groupSettlementDuration)
	}
	if group.Status == enum.GroupStatusSettling && group.SettlementDeadlineAt != nil {
		if group.SettlementDeadlineAt.Sub(now) <= 24*time.Hour {
			return "settling-last-day"
		}
		return "settling-start"
	}
	return ""
}

func (s *GroupPlanService) sendGroupReminders(ctx context.Context, notifications adapter.NotificationService, groupID int64) error {
	return s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.repo.FindGroup(tx, groupID, true)
		if err != nil {
			return err
		}
		key := reminderKey(group, time.Now())
		if key == "" {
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
		members, err := s.groups.ListActiveMembers(tx, groupID)
		if err != nil {
			return err
		}
		pending, err := s.repo.PendingSettlementTotals(tx, groupID)
		if err != nil {
			return err
		}
		outstanding := make(map[int64]int64, len(positions))
		for _, position := range positions {
			if position.NetToman < 0 {
				outstanding[position.MemberID] = -position.NetToman
			}
		}
		review := make(map[int64]int64)
		for _, payment := range pending {
			outstanding[payment.FromMemberID] = max(outstanding[payment.FromMemberID]-payment.AmountToman, 0)
			total := review[payment.ToMemberID]
			review[payment.ToMemberID] = total + min(math.MaxInt64-total, payment.AmountToman)
		}
		for _, member := range members {
			if member.LeftAt != nil {
				continue
			}
			if member.User == nil || member.User.Status != enum.UserStatusActive {
				continue
			}
			if amount := outstanding[member.ID]; amount > 0 {
				if err := s.sendReminder(tx, notifications, group, member.UserID, key, payload.WSEventSettlementDebtReminder, amount); err != nil {
					return err
				}
			}
			if amount := review[member.ID]; amount > 0 && group.Status == enum.GroupStatusSettling {
				if err := s.sendReminder(tx, notifications, group, member.UserID, "review-"+key, payload.WSEventSettlementReviewReminder, amount); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *GroupPlanService) sendReminder(ctx context.Context, notifications adapter.NotificationService, group *entity.Group, userID int64, key string, event payload.WSEvent, amount int64) error {
	claimed, err := s.repo.ClaimDebtReminder(ctx, group.ID, userID, key)
	if err != nil || !claimed {
		return err
	}
	return notifications.DispatchToUser(ctx, userID, nil, &group.ID, event, payload.SettlementReminderData{
		GroupID: group.ID, GroupName: group.Title, AmountToman: amount, DeadlineAt: group.SettlementDeadlineAt,
	})
}
