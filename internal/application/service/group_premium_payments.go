package service

import (
	"context"
	"math"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
)

func toPremiumPayment(payment domainDB.GroupPremiumPayment) dto.GroupPremiumPaymentResponse {
	var kind enum.GroupPremiumPaymentKind
	topUps := 0
	for _, change := range []struct {
		quantity int64
		kind     enum.GroupPremiumPaymentKind
	}{
		{payment.AddedMembers, enum.GroupPremiumPaymentMembers},
		{payment.ExtraDays, enum.GroupPremiumPaymentDuration},
		{payment.AddedStorageBytes, enum.GroupPremiumPaymentStorage},
		{payment.AddedHamyarUses, enum.GroupPremiumPaymentHamyar},
	} {
		if change.quantity > 0 {
			kind = change.kind
			topUps++
		}
	}
	if payment.IsInitial {
		kind = enum.GroupPremiumPaymentActivation
	} else if topUps != 1 {
		kind = enum.GroupPremiumPaymentMixed
	}

	var amount *int64
	status := enum.GroupPremiumShareUnpriced
	if payment.TokenPriceToman != nil {
		value := payment.PriceTokens * *payment.TokenPriceToman
		amount, status = &value, enum.GroupPremiumShareUnshared
	}
	if payment.SharedExpenseID != nil {
		status = enum.GroupPremiumShareShared
	}
	return dto.GroupPremiumPaymentResponse{
		ID: *payment.WalletTransactionID, Kind: kind, PayerUserID: payment.OwnerID, PayerName: payment.PayerName,
		PurchasedAt: payment.PurchasedAt, PaidTokens: payment.PriceTokens, TokenPriceToman: payment.TokenPriceToman,
		AmountToman: amount, AddedMembers: payment.AddedMembers, ExtraDays: payment.ExtraDays,
		AddedStorageBytes: payment.AddedStorageBytes, AddedHamyarUses: payment.AddedHamyarUses,
		ShareStatus: status, ExpenseID: payment.SharedExpenseID,
	}
}

func premiumSharePreview(amount, members int64) dto.PremiumSharePreview {
	preview := dto.PremiumSharePreview{Members: members}
	if members > 0 {
		preview.MinShareToman = amount / members
		preview.MaxShareToman = preview.MinShareToman
		if amount%members > 0 {
			preview.MaxShareToman++
		}
	}
	return preview
}

func (s *GroupPlanService) PremiumPayments(ctx context.Context, userID, groupID int64, page, limit, offset int) (*dto.GroupPremiumPaymentsResponse, error) {
	var response *dto.GroupPremiumPaymentsResponse
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.authorizedGroup(tx, userID, groupID, false, true)
		if err != nil {
			return err
		}
		response, err = s.premiumPayments(tx, group, userID, page, limit, offset)
		return err
	})
	return response, err
}

func (s *GroupPlanService) premiumPayments(ctx context.Context, group *entity.Group, userID int64, page, limit, offset int) (*dto.GroupPremiumPaymentsResponse, error) {
	totals, err := s.repo.PremiumPaymentTotals(ctx, group.ID)
	if err != nil {
		return nil, err
	}
	payments, err := s.repo.ListPremiumPayments(ctx, group.ID, limit, offset)
	if err != nil {
		return nil, err
	}
	usage, err := s.repo.Usage(ctx, group.ID)
	if err != nil {
		return nil, err
	}
	response := dto.GroupPremiumPaymentsResponse{
		Items:      make([]dto.GroupPremiumPaymentResponse, 0, len(payments)),
		Pagination: dto.PaginationResponse{Page: page, Limit: limit},
	}
	summary := &response.Summary
	summary.ExpenseIDs = make([]int64, 0)
	summary.SharePreview.Members = usage.ActiveMembers
	for _, payer := range totals {
		response.Pagination.Total += payer.PaymentCount
		summary.ShareableCount += payer.UnsharedCount
		summary.UnpricedCount += payer.UnpricedCount
		if payer.TotalTokens > math.MaxInt64-summary.TotalTokens || payer.TotalAmountToman > math.MaxInt64-summary.TotalPricedToman {
			return nil, exception.ErrFinancialAmountOutOfRange
		}
		summary.TotalTokens += payer.TotalTokens
		summary.UnsharedTokens += payer.UnsharedTokens
		summary.TotalPricedToman += payer.TotalAmountToman
		summary.UnsharedPricedToman += payer.UnsharedAmountToman
		split := premiumSharePreview(payer.TotalAmountToman, usage.ActiveMembers)
		summary.SharePreview.MinShareToman += split.MinShareToman
		summary.SharePreview.MaxShareToman += split.MaxShareToman
		if payer.ExpenseID != nil {
			summary.ExpenseIDs = append(summary.ExpenseIDs, *payer.ExpenseID)
		}
	}
	for _, payment := range payments {
		response.Items = append(response.Items, toPremiumPayment(payment))
	}
	summary.CanShare = group.CreatedByUserID == userID && group.IsActiveAt(time.Now()) && summary.ShareableCount > 0
	return &response, nil
}

func (s *GroupPlanService) SharePremiumPayments(ctx context.Context, userID, groupID int64) (*dto.GroupPremiumPaymentsResponse, error) {
	var response *dto.GroupPremiumPaymentsResponse
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.authorizedGroup(tx, userID, groupID, true, true)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if !group.IsActiveAt(now) {
			return exception.ErrGroupInactive
		}
		totals, err := s.repo.PremiumPaymentTotals(tx, groupID)
		if err != nil {
			return err
		}
		var hasUnsharedPayments bool
		for _, payer := range totals {
			hasUnsharedPayments = hasUnsharedPayments || payer.UnsharedCount > 0
		}
		if hasUnsharedPayments {
			members, err := s.groups.ListActiveMembers(tx, groupID)
			if err != nil {
				return err
			}
			shares := make([]dto.ExpenseShareRequest, 0, len(members))
			for _, member := range members {
				if member.IsActive() {
					shares = append(shares, dto.ExpenseShareRequest{MemberID: member.ID})
				}
			}
			for _, payer := range totals {
				if payer.TotalAmountToman > 0 {
					if err := s.recordPremiumExpense(tx, groupID, payer, shares, now); err != nil {
						return err
					}
				}
			}
		}
		response, err = s.premiumPayments(tx, group, userID, 1, 20, 0)
		return err
	})
	if err == nil {
		s.logger().Info(ctx, "premium expenses shared", domainlogger.String("event", "premium.share"), domainlogger.Int64("group_id", groupID), domainlogger.Int64("user_id", userID))
	}
	return response, err
}

func (s *GroupPlanService) recordPremiumExpense(ctx context.Context, groupID int64, payer domainDB.GroupPremiumPaymentTotals, shares []dto.ExpenseShareRequest, now time.Time) error {
	expense, err := newExpense(dto.SaveExpenseRequest{
		Title: "پرمیوم اکیپ", TotalAmountToman: payer.TotalAmountToman, OccurredAt: &now,
		SplitType: enum.ExpenseSplitTypeEqual, Shares: shares,
	})
	if err != nil {
		return err
	}
	expense.GroupID, expense.CreatedByMemberID, expense.ExpenseType = groupID, payer.PayerMemberID, enum.ExpenseTypePremium
	if payer.ExpenseID == nil {
		err = s.expenses.CreateWithShares(ctx, expense)
	} else {
		stored, findErr := s.expenses.FindByID(ctx, groupID, *payer.ExpenseID)
		if findErr != nil {
			return findErr
		}
		expense.ID, expense.OccurredAt = stored.ID, stored.OccurredAt
		err = s.expenses.UpdateWithShares(ctx, expense)
	}
	if err != nil {
		return err
	}
	return s.repo.LinkPremiumPayments(ctx, groupID, payer.PayerID, expense.ID)
}
