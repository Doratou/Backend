package service

import (
	"context"
	"errors"
	"log"
	"math"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

func groupTransitionDue(group *entity.Group, now time.Time) bool {
	switch group.Status {
	case enum.GroupStatusActive:
		return group.PremiumUntil != nil && !group.PremiumUntil.After(now)
	case enum.GroupStatusSettling:
		return group.SettlementDeadlineAt != nil && !group.SettlementDeadlineAt.After(now)
	default:
		return false
	}
}

func (s *GroupPlanService) Advance(ctx context.Context, groupID int64) error {
	return s.advance(ctx, groupID, false)
}

func (s *GroupPlanService) advance(ctx context.Context, groupID int64, includePreviouslyClosed bool) error {
	group, err := s.repo.FindGroup(ctx, groupID, false)
	if errors.Is(err, exception.ErrGroupNotFound) {
		return nil
	}
	if err != nil || !(groupTransitionDue(group, time.Now()) || includePreviouslyClosed && group.Status == enum.GroupStatusClosed) {
		return err
	}
	var closedEv *event.GroupClosed
	err = s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.repo.FindGroup(tx, groupID, true)
		if errors.Is(err, exception.ErrGroupNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if includePreviouslyClosed && group.Status == enum.GroupStatusClosed {
			snapshot, err := s.repo.FindSettlementSnapshot(tx, groupID)
			if err != nil || snapshot != nil {
				return err
			}
			return s.saveSettlementSnapshot(tx, groupID)
		}
		now := time.Now().UTC()
		if !groupTransitionDue(group, now) {
			return nil
		}
		if group.Status == enum.GroupStatusActive {
			if err := s.repo.EnterSettlement(tx, groupID, *group.PremiumUntil); err != nil {
				return err
			}
			group.Status = enum.GroupStatusSettling
			if group.PremiumUntil.Add(groupSettlementDuration).After(now) {
				closedEv, err = s.closeGroupIfSettledWithEvent(tx, group)
				return err
			}
		}
		closedEv, err = s.closeGroupWithEvent(tx, group, groupID)
		return err
	})
	if err != nil {
		return err
	}
	s.publishGroupClosed(ctx, closedEv)
	return nil
}

func (s *GroupPlanService) changeStatus(ctx context.Context, userID, groupID int64, role enum.UserRole, status enum.GroupStatus, closeIfSettled bool) error {
	var closedEv *event.GroupClosed
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.repo.FindGroup(tx, groupID, true)
		if err != nil {
			return err
		}
		if role != enum.UserRoleAdmin && group.CreatedByUserID != userID {
			return exception.ErrGroupForbidden
		}
		if groupadmin.Allows(tx, userID, groupID, groupadmin.ManageGroup) && (status == enum.GroupStatusActive || group.Status == enum.GroupStatusClosed && status != enum.GroupStatusClosed) {
			return exception.ErrAdminGroupInvalidTransition
		}
		if group.Status != status {
			if status == enum.GroupStatusClosed {
				if group.Status == enum.GroupStatusActive {
					if err := s.groups.SetStatus(tx, groupID, enum.GroupStatusSettling); err != nil {
						return err
					}
				}
				closedEv, err = s.closeGroupWithEvent(tx, group, groupID)
				return err
			}
			if err := s.groups.SetStatus(tx, groupID, status); err != nil {
				return err
			}
			group.Status = status
		}
		if closeIfSettled {
			closedEv, err = s.closeGroupIfSettledWithEvent(tx, group)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.publishGroupClosed(ctx, closedEv)
	return nil
}

func (s *GroupPlanService) closeGroupIfSettled(ctx context.Context, group *entity.Group) error {
	_, err := s.closeGroupIfSettledWithEvent(ctx, group)
	return err
}

func (s *GroupPlanService) closeGroupIfSettledWithEvent(ctx context.Context, group *entity.Group) (*event.GroupClosed, error) {
	if group.Status != enum.GroupStatusSettling {
		return nil, nil
	}
	groupID := group.ID
	pending, err := s.repo.HasPendingSettlements(ctx, groupID)
	if err != nil || pending {
		return nil, err
	}
	ledger, err := loadFinancialLedger(ctx, s.balances, groupID)
	if err != nil {
		return nil, err
	}
	positions, err := ledger.Positions()
	if err != nil {
		return nil, financialCalculationError(err)
	}
	for _, position := range positions {
		if position.NetToman != 0 {
			return nil, nil
		}
	}
	if err := s.groups.SetStatus(ctx, groupID, enum.GroupStatusClosed); err != nil {
		return nil, err
	}
	if err := s.saveSettlementPositions(ctx, groupID, ledger, positions); err != nil {
		return nil, err
	}
	group.Status = enum.GroupStatusClosed
	return s.buildGroupClosedEvent(ctx, group, groupID)
}

func (s *GroupPlanService) closeGroup(ctx context.Context, groupID int64) error {
	_, err := s.closeGroupWithEvent(ctx, nil, groupID)
	return err
}

func (s *GroupPlanService) closeGroupWithEvent(ctx context.Context, group *entity.Group, groupID int64) (*event.GroupClosed, error) {
	if err := s.repo.CancelPendingSettlements(ctx, groupID, time.Now().UTC()); err != nil {
		return nil, err
	}
	if err := s.groups.SetStatus(ctx, groupID, enum.GroupStatusClosed); err != nil {
		return nil, err
	}
	if err := s.saveSettlementSnapshot(ctx, groupID); err != nil {
		return nil, err
	}
	return s.buildGroupClosedEvent(ctx, group, groupID)
}

func (s *GroupPlanService) buildGroupClosedEvent(ctx context.Context, group *entity.Group, groupID int64) (*event.GroupClosed, error) {
	var title string
	var ownerUserID int64
	if group != nil {
		title = group.Title
		ownerUserID = group.CreatedByUserID
	} else if s.repo != nil {
		loaded, err := s.repo.FindGroup(ctx, groupID, false)
		if err != nil {
			return nil, err
		}
		title = loaded.Title
		ownerUserID = loaded.CreatedByUserID
	}

	var memberUserIDs []int64
	if s.groups != nil {
		members, err := s.groups.ListActiveMembers(ctx, groupID)
		if err != nil {
			return nil, err
		}
		seen := make(map[int64]struct{}, len(members))
		memberUserIDs = make([]int64, 0, len(members))
		for _, m := range members {
			if m.UserID <= 0 {
				continue
			}
			if _, ok := seen[m.UserID]; ok {
				continue
			}
			seen[m.UserID] = struct{}{}
			memberUserIDs = append(memberUserIDs, m.UserID)
		}
	}

	return &event.GroupClosed{
		BaseEvent:     event.BaseEvent{At: time.Now().UTC()},
		GroupID:       groupID,
		GroupTitle:    title,
		OwnerUserID:   ownerUserID,
		MemberUserIDs: memberUserIDs,
	}, nil
}

func (s *GroupPlanService) publishGroupClosed(ctx context.Context, closedEv *event.GroupClosed) {
	if closedEv == nil || s.eventPub == nil {
		return
	}
	if err := event.Publish(ctx, s.eventPub, *closedEv); err != nil {
		log.Printf("[EVENTBUS WARNING] failed to publish GroupClosed for group %d: %v", closedEv.GroupID, err)
	}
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

func (s *GroupPlanService) RunLifecycle(ctx context.Context, uploads adapter.AttachmentService) {
	lifecycle := time.NewTicker(30 * time.Second)
	defer lifecycle.Stop()
	reminders := time.NewTicker(15 * time.Minute)
	defer reminders.Stop()
	s.processDueGroups(ctx)
	s.processSettledGroups(ctx)
	s.processReminders(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-lifecycle.C:
			s.processDueGroups(ctx)
			if err := uploads.CleanupExpiredUploads(ctx); err != nil && ctx.Err() == nil {
				s.logger().Error(ctx, "expired upload cleanup failed", domainlogger.Error(err))
			}
		case <-reminders.C:
			s.processSettledGroups(ctx)
			s.processReminders(ctx)
		}
	}
}

func (s *GroupPlanService) processDueGroups(ctx context.Context) {
	ids, err := s.repo.DueGroups(ctx, 100)
	if err != nil {
		if ctx.Err() == nil {
			s.logger().Error(ctx, "list due groups failed", domainlogger.Error(err))
		}
		return
	}
	for _, id := range ids {
		if err := s.advance(ctx, id, true); err != nil && ctx.Err() == nil {
			s.logger().Error(ctx, "group lifecycle failed", domainlogger.Int64("group_id", id), domainlogger.Error(err))
		}
	}
}

func (s *GroupPlanService) processSettledGroups(ctx context.Context) {
	var cursor int64
	for ctx.Err() == nil {
		ids, err := s.repo.SettlingGroupsWithoutPending(ctx, cursor, 100)
		if err != nil {
			s.logger().Error(ctx, "list settling groups failed", domainlogger.Error(err))
			return
		}
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			var closedEv *event.GroupClosed
			err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
				group, err := s.repo.FindGroup(tx, id, true)
				if errors.Is(err, exception.ErrGroupNotFound) {
					return nil
				}
				if err != nil {
					return err
				}
				closedEv, err = s.closeGroupIfSettledWithEvent(tx, group)
				return err
			})
			if err != nil && ctx.Err() == nil {
				s.logger().Error(ctx, "close settled group failed", domainlogger.Int64("group_id", id), domainlogger.Error(err))
			} else if err == nil {
				s.publishGroupClosed(ctx, closedEv)
			}
		}
		cursor = ids[len(ids)-1]
	}
}

func (s *GroupPlanService) processReminders(ctx context.Context) {
	var cursor int64
	for ctx.Err() == nil {
		ids, err := s.repo.DebtReminderGroups(ctx, cursor, 100)
		if err != nil {
			s.logger().Error(ctx, "list reminder groups failed", domainlogger.Error(err))
			return
		}
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			if err := s.sendGroupReminders(ctx, id); err != nil && ctx.Err() == nil {
				s.logger().Error(ctx, "send debt reminder failed", domainlogger.Int64("group_id", id), domainlogger.Error(err))
			}
		}
		cursor = ids[len(ids)-1]
	}
}

func reminderKey(group *entity.Group, now time.Time) string {
	if groupTransitionDue(group, now) {
		return ""
	}
	if group.Status == enum.GroupStatusSettling && group.SettlementDeadlineAt != nil {
		if group.SettlementDeadlineAt.Sub(now) <= 24*time.Hour {
			return "settling-last-day"
		}
		return "settling-start"
	}
	return ""
}

func (s *GroupPlanService) sendGroupReminders(ctx context.Context, groupID int64) error {
	var dueReminders []event.Event
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.repo.FindGroup(tx, groupID, true)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		key := reminderKey(group, now)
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
				claimed, err := s.repo.ClaimDebtReminder(tx, group.ID, member.UserID, key)
				if err != nil {
					return err
				}
				if claimed {
					dueReminders = append(dueReminders, event.SettlementDebtReminderDue{
						BaseEvent:    event.BaseEvent{At: now},
						GroupID:      group.ID,
						GroupTitle:   group.Title,
						DebtorUserID: member.UserID,
						AmountToman:  amount,
						DeadlineAt:   group.SettlementDeadlineAt,
					})
				}
			}
			if amount := review[member.ID]; amount > 0 && group.Status == enum.GroupStatusSettling {
				claimed, err := s.repo.ClaimDebtReminder(tx, group.ID, member.UserID, "review-"+key)
				if err != nil {
					return err
				}
				if claimed {
					dueReminders = append(dueReminders, event.SettlementReviewReminderDue{
						BaseEvent:          event.BaseEvent{At: now},
						GroupID:            group.ID,
						GroupTitle:         group.Title,
						CreditorUserID:     member.UserID,
						PendingAmountToman: amount,
						DeadlineAt:         group.SettlementDeadlineAt,
					})
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return event.Publish(ctx, s.eventPub, dueReminders...)
}
