package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/google/uuid"
)

const (
	premiumQuoteTTL         = 5 * time.Minute
	groupSettlementDuration = 7 * 24 * time.Hour
	initialPremiumTokens    = 10
	premiumSeatDayTokens    = 2
	premiumStorageTokens    = 7
	premiumHamyarTokens     = 5
	premiumPricingVersion   = 3
	mebibyte                = 1 << 20
)

type GroupPlanService struct {
	repo     domainDB.GroupPlanRepository
	groups   domainDB.GroupRepository
	users    domainDB.UserRepository
	wallet   domainDB.WalletRepository
	prices   domainDB.TokenPriceRepository
	expenses domainDB.ExpenseRepository
	balances domainDB.FinancialReportRepository
	trx      database.TrxManager
	eventPub event.Publisher
}

func NewGroupPlanService(repo domainDB.GroupPlanRepository, groups domainDB.GroupRepository, users domainDB.UserRepository, wallet domainDB.WalletRepository, prices domainDB.TokenPriceRepository, expenses domainDB.ExpenseRepository, balances domainDB.FinancialReportRepository, trx database.TrxManager, eventPub event.Publisher) *GroupPlanService {
	event.Register(eventPub,
		event.SettlementDebtReminderDue{},
		event.SettlementReviewReminderDue{},
	)
	return &GroupPlanService{repo: repo, groups: groups, users: users, wallet: wallet, prices: prices, expenses: expenses, balances: balances, trx: trx, eventPub: eventPub}
}

func (s *GroupPlanService) authorizedGroup(ctx context.Context, userID, groupID int64, ownerOnly, lock bool) (*entity.Group, error) {
	group, err := s.repo.FindGroup(ctx, groupID, lock)
	if err != nil {
		return nil, err
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Status != enum.UserStatusActive {
		return nil, exception.ErrUserInactive
	}
	if ownerOnly && group.CreatedByUserID != userID {
		return nil, exception.ErrGroupOwnerRequired
	}
	member, err := s.groups.IsActiveMember(ctx, groupID, userID)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, exception.ErrGroupForbidden
	}
	return group, nil
}

func groupPlanResponse(group *entity.Group, usage domainDB.GroupPlanUsage, viewerID int64, now time.Time) dto.GroupPlanResponse {
	plan := enum.GroupPlanFree
	limit := int64(entity.FreeGroupMemberLimit)
	var totalDays, remainingDays, totalHamyar int64
	if group.IsPremium {
		plan = enum.GroupPlanPremium
		if group.PremiumMemberLimit > 0 {
			limit = group.PremiumMemberLimit
		}
		if group.PremiumUntil != nil {
			remainingDays = premiumDaysBetween(now, *group.PremiumUntil)
			if usage.PremiumStartedAt != nil {
				totalDays = premiumDaysBetween(*usage.PremiumStartedAt, *group.PremiumUntil)
			}
			totalHamyar = entity.InitialHamyarUses + usage.PaidHamyarUses
		}
	}
	canManage := group.CreatedByUserID == viewerID && group.IsActiveAt(now)
	return dto.GroupPlanResponse{
		GroupID: group.ID, OwnerUserID: group.CreatedByUserID, Status: group.Status, Plan: plan,
		PremiumUntil: group.PremiumUntil, SettlementDeadlineAt: group.SettlementDeadlineAt,
		PremiumStartedAt: usage.PremiumStartedAt, PremiumTotalDays: totalDays, PremiumRemainingDays: remainingDays,
		ActiveMembers: usage.ActiveMembers, MemberLimit: limit,
		StorageLimitBytes:           entity.GroupBaseStorageBytes + group.PremiumStorageBytes,
		StorageBaseBytes:            entity.GroupBaseStorageBytes,
		StoragePurchasedBytes:       group.PremiumStorageBytes,
		StorageUsedBytes:            usage.StorageUsedBytes,
		SettlementReceiptLimitBytes: group.SettlementReceiptLimitBytes,
		SettlementReceiptUsedBytes:  usage.SettlementReceiptUsedBytes,
		HamyarUsesRemaining:         group.HamyarUsesRemaining,
		HamyarUsesTotal:             totalHamyar,
		CanUseHamyar:                canManage && group.PremiumUntil != nil && group.HamyarUsesRemaining > 0,
		CanManage:                   canManage,
	}
}

func (s *GroupPlanService) Get(ctx context.Context, userID, groupID int64) (*dto.GroupPlanResponse, error) {
	var response dto.GroupPlanResponse
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.authorizedGroup(tx, userID, groupID, false, true)
		if err != nil {
			return err
		}
		usage, err := s.repo.Usage(tx, groupID)
		if err != nil {
			return err
		}
		response = groupPlanResponse(group, usage, userID, time.Now())
		return nil
	})
	return &response, err
}

func (s *GroupPlanService) Quote(ctx context.Context, userID, groupID int64, req dto.GroupPremiumQuoteRequest) (*dto.GroupPremiumQuoteResponse, error) {
	var response dto.GroupPremiumQuoteResponse
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.authorizedGroup(tx, userID, groupID, true, true)
		if err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		if !group.IsActiveAt(now) {
			return exception.ErrGroupInactive
		}
		usage, err := s.repo.Usage(tx, groupID)
		if err != nil {
			return err
		}
		quote, price, err := premiumPrice(group, usage, req, now)
		if err != nil {
			return err
		}
		quote.ID = uuid.NewString()
		quote.GroupID, quote.OwnerID, quote.PlanVersion = groupID, userID, group.PlanVersion
		quote.PricingVersion = premiumPricingVersion
		rate, err := s.premiumTokenRate(tx)
		if err != nil {
			return err
		}
		if quote.PriceTokens > math.MaxInt64/rate {
			return exception.ErrPremiumInvalidSelection
		}
		account, err := s.users.FindByID(tx, userID)
		if err != nil {
			return err
		}
		quote.TokenPriceToman = &rate
		quote.ExpiresAt = now.Add(premiumQuoteTTL)
		if group.PremiumUntil != nil && quote.ExpiresAt.After(*group.PremiumUntil) {
			quote.ExpiresAt = *group.PremiumUntil
		}
		if err := s.repo.CreateQuote(tx, &quote); err != nil {
			return err
		}
		projected := *group
		applyPremiumQuote(&projected, quote, now)
		price.QuoteID, price.ExpiresAt = quote.ID, quote.ExpiresAt
		price.TokenPriceToman, price.AmountToman = rate, quote.PriceTokens*rate
		price.WalletBalanceTokens = account.Wallet
		if remaining := account.Wallet - price.PriceTokens; remaining >= 0 {
			price.WalletAfterTokens = &remaining
		} else {
			price.MissingTokens = -remaining
		}
		price.SharePreview = premiumSharePreview(price.AmountToman, usage.ActiveMembers)
		price.ResultingPlan = groupPlanResponse(&projected, premiumUsageAfterPurchase(usage, quote, now), userID, now)
		response = price
		return nil
	})
	return &response, err
}

func premiumPrice(group *entity.Group, usage domainDB.GroupPlanUsage, req dto.GroupPremiumQuoteRequest, now time.Time) (entity.GroupPremiumQuote, dto.GroupPremiumQuoteResponse, error) {
	quote := entity.GroupPremiumQuote{}
	price := dto.GroupPremiumQuoteResponse{}
	if req.ExtraDays < 0 ||
		req.ExtraStorageMiB < 0 || req.ExtraStorageMiB > math.MaxInt64/mebibyte || req.ExtraStorageMiB%entity.PremiumStorageStepMiB != 0 ||
		req.ExtraStorageGiB < 0 || req.ExtraStorageGiB > math.MaxInt64/entity.GroupStoragePurchaseBytes ||
		(req.ExtraStorageGiB > 0 && req.ExtraStorageMiB > 0) || req.ExtraHamyarUses < 0 {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	initial := group.PremiumUntil == nil
	limit := group.PremiumMemberLimit
	if req.MemberLimit != nil {
		limit = *req.MemberLimit
	}
	if limit < max(usage.ActiveMembers, 1) || limit < group.PremiumMemberLimit ||
		(initial && (req.ExtraDays == 0 || req.ExtraHamyarUses > 0)) {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	quote.MemberLimit, quote.ExtraDays = limit, req.ExtraDays
	quote.IsInitial, quote.AddedMembers = initial, limit-group.PremiumMemberLimit
	storageMiB := req.ExtraStorageMiB + req.ExtraStorageGiB*1024
	quote.AddedStorageBytes = storageMiB * mebibyte
	quote.AddedHamyarUses = req.ExtraHamyarUses
	storageLimit := entity.GroupBaseStorageBytes + group.PremiumStorageBytes
	if quote.AddedStorageBytes > math.MaxInt64-storageLimit ||
		quote.AddedHamyarUses > math.MaxInt64-group.HamyarUsesRemaining ||
		quote.AddedHamyarUses > math.MaxInt64-entity.InitialHamyarUses-usage.PaidHamyarUses ||
		usage.StorageUsedBytes > storageLimit+quote.AddedStorageBytes {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	var remainingDays int64
	start := now
	if initial {
		price.BaseTokens = initialPremiumTokens
	} else {
		start = *group.PremiumUntil
		remainingDays = premiumDaysBetween(now, start)
	}
	lastDay := time.Date(9999, time.December, 31, 23, 59, 59, 999999000, time.UTC)
	if req.ExtraDays > (lastDay.Unix()-start.Unix())/86400 {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	seatDays, err := premiumSeatDays(limit, req.ExtraDays, quote.AddedMembers, remainingDays)
	if err != nil || seatDays > math.MaxInt64/(10*premiumSeatDayTokens) {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	price.CapacityTokens = seatDays * premiumSeatDayTokens
	price.CapacityTenthsOfToken = price.CapacityTokens * 10
	price.StorageTokens = premiumStorageTokens * ((storageMiB + entity.PremiumStorageStepMiB - 1) / entity.PremiumStorageStepMiB)
	discountable := price.BaseTokens + price.CapacityTokens + price.StorageTokens
	if req.ExtraHamyarUses > (math.MaxInt64-discountable)/premiumHamyarTokens {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	price.HamyarTokens = premiumHamyarTokens * req.ExtraHamyarUses
	price.SubtotalTokens = discountable + price.HamyarTokens
	price.DiscountTokens = premiumDiscountTokens(discountable)
	price.PriceTokens = price.SubtotalTokens - price.DiscountTokens
	quote.PriceTokens = price.PriceTokens
	if quote.PriceTokens <= 0 {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	return quote, price, nil
}

func premiumSeatDays(seats, days, addedSeats, remainingDays int64) (int64, error) {
	if days > math.MaxInt64/seats {
		return 0, exception.ErrPremiumInvalidSelection
	}
	total := seats * days
	if remainingDays > 0 && addedSeats > (math.MaxInt64-total)/remainingDays {
		return 0, exception.ErrPremiumInvalidSelection
	}
	return total + addedSeats*remainingDays, nil
}

func premiumDaysBetween(start, end time.Time) int64 {
	const dayMicroseconds = int64(24 * time.Hour / time.Microsecond)
	return (max(end.UnixMicro()-start.UnixMicro(), 0) + dayMicroseconds - 1) / dayMicroseconds
}

func premiumUsageAfterPurchase(usage domainDB.GroupPlanUsage, quote entity.GroupPremiumQuote, now time.Time) domainDB.GroupPlanUsage {
	if quote.IsInitial {
		usage.PremiumStartedAt = &now
	}
	usage.PaidHamyarUses += quote.AddedHamyarUses
	return usage
}

func (s *GroupPlanService) premiumTokenRate(ctx context.Context) (int64, error) {
	price, err := s.prices.CurrentPrice(ctx)
	if err != nil {
		return 0, err
	}
	if price.PriceToman <= 0 {
		return 0, exception.ErrWalletPriceUnavailable
	}
	return price.PriceToman, nil
}

func premiumDiscountTokens(subtotal int64) int64 {
	const (
		discountStart     = 30
		fullDiscountAt    = 120
		discountScale     = 20.0
		maxDiscountTenths = 3
	)
	if subtotal <= discountStart {
		return 0
	}
	if subtotal >= fullDiscountAt {
		return subtotal/10*maxDiscountTenths + subtotal%10*maxDiscountTenths/10
	}
	progress := -math.Expm1(-float64(subtotal-discountStart) / discountScale)
	fullProgress := -math.Expm1(-(fullDiscountAt - discountStart) / discountScale)
	discount := float64(subtotal) * (maxDiscountTenths / 10.0) * (progress / fullProgress)
	return int64(discount)
}

func applyPremiumQuote(group *entity.Group, quote entity.GroupPremiumQuote, now time.Time) {
	start := now
	if group.PremiumUntil == nil {
		group.HamyarUsesRemaining += entity.InitialHamyarUses
	} else {
		start = *group.PremiumUntil
	}
	until := start.UTC().AddDate(0, 0, int(quote.ExtraDays))
	group.PremiumUntil = &until
	group.IsPremium = true
	group.PremiumMemberLimit = quote.MemberLimit
	group.PremiumStorageBytes += quote.AddedStorageBytes
	group.HamyarUsesRemaining += quote.AddedHamyarUses
	group.PlanVersion++
}

func (s *GroupPlanService) Purchase(ctx context.Context, userID, groupID int64, quoteID, key string) (*dto.GroupPremiumPurchaseResponse, bool, error) {
	if len(key) == 0 || len(key) > 128 || strings.ContainsFunc(key, func(r rune) bool { return r < '!' || r > '~' }) {
		return nil, false, exception.ErrBadRequest
	}
	walletKey := fmt.Sprintf("premium purchase %x", sha256.Sum256([]byte(key)))
	var response dto.GroupPremiumPurchaseResponse
	var created bool
	err := s.trx.WithTransaction(ctx, func(tx context.Context) error {
		group, err := s.authorizedGroup(tx, userID, groupID, true, true)
		if err != nil {
			return err
		}
		account, err := s.wallet.LockAccount(tx, userID)
		if err != nil {
			return err
		}
		if account.Status != enum.UserStatusActive {
			return exception.ErrUserInactive
		}
		quote, err := s.repo.FindQuote(tx, quoteID, groupID, userID)
		if err != nil {
			return err
		}
		previous, err := s.wallet.FindByIdempotencyKey(tx, userID, walletKey)
		if err != nil {
			return err
		}
		if previous != nil || quote.WalletTransactionID != nil {
			if previous == nil || quote.WalletTransactionID == nil || previous.ID != *quote.WalletTransactionID {
				return exception.ErrWalletIdempotencyConflict
			}
			if err := json.Unmarshal(quote.PurchaseResponse, &response); err != nil {
				return exception.Wrap(exception.ErrInternal, err)
			}
			response.WalletTransaction.GroupID = previous.GroupID
			response.WalletTransaction.GroupTitle = previous.GroupTitle
			return nil
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		if !group.IsActiveAt(now) {
			return exception.ErrGroupInactive
		}
		if !quote.ExpiresAt.After(now) || quote.PlanVersion != group.PlanVersion || quote.PricingVersion != premiumPricingVersion {
			return exception.ErrPremiumQuoteStale
		}
		usage, err := s.repo.Usage(tx, groupID)
		if err != nil {
			return err
		}
		if usage.ActiveMembers > quote.MemberLimit ||
			usage.StorageUsedBytes > entity.GroupBaseStorageBytes+group.PremiumStorageBytes+quote.AddedStorageBytes {
			return exception.ErrPremiumQuoteStale
		}
		if account.Wallet < quote.PriceTokens {
			return exception.ErrWalletInsufficientBalance
		}
		rate, err := s.premiumTokenRate(tx)
		if err != nil {
			return err
		}
		if quote.TokenPriceToman == nil || *quote.TokenPriceToman != rate {
			return exception.ErrPremiumQuoteStale
		}
		applyPremiumQuote(group, *quote, now)
		if err := s.repo.UpdatePremium(tx, group); err != nil {
			return err
		}
		if err := s.users.UpdateWallet(tx, userID, -quote.PriceTokens); err != nil {
			return err
		}
		transaction := entity.WalletTransaction{
			UserID: userID, Type: enum.WalletTransactionSpend, Status: enum.WalletTransactionSucceeded,
			Description: fmt.Sprintf("Premium plan for group %d", groupID), TokenAmount: quote.PriceTokens,
			GroupID: &group.ID, GroupTitle: &group.Title,
			BalanceAfter: account.Wallet - quote.PriceTokens, IdempotencyKey: &walletKey, CreatedAt: now,
		}
		if err := s.wallet.CreateTransaction(tx, &transaction); err != nil {
			return err
		}
		quote.WalletTransactionID = &transaction.ID
		payment := toPremiumPayment(domainDB.GroupPremiumPayment{GroupPremiumQuote: *quote, PurchasedAt: now, PayerName: account.Name})
		response = dto.GroupPremiumPurchaseResponse{
			Plan:              groupPlanResponse(group, premiumUsageAfterPurchase(usage, *quote, now), userID, now),
			WalletTransaction: walletTransactionResponse(transaction), Payment: &payment,
		}
		saved, err := json.Marshal(response)
		if err != nil {
			return exception.Wrap(exception.ErrInternal, err)
		}
		if err := s.repo.CompleteQuote(tx, quote.ID, transaction.ID, saved); err != nil {
			return err
		}
		created = true
		return nil
	})
	return &response, created, err
}

// ConsumeHamyar is called in the same transaction as saving a generated suggestion.
func (s *GroupPlanService) ConsumeHamyar(ctx context.Context, userID, groupID int64) error {
	group, err := s.authorizedGroup(ctx, userID, groupID, true, true)
	if err != nil {
		return err
	}
	if !group.IsActiveAt(time.Now()) || group.PremiumUntil == nil || group.HamyarUsesRemaining == 0 {
		return exception.ErrGroupHamyarQuota
	}
	group.HamyarUsesRemaining--
	return s.repo.UpdatePremium(ctx, group)
}

func (s *GroupPlanService) CheckHamyar(ctx context.Context, userID, groupID int64) error {
	group, err := s.authorizedGroup(ctx, userID, groupID, true, false)
	if err != nil {
		return err
	}
	if !group.IsActiveAt(time.Now()) || group.PremiumUntil == nil || group.HamyarUsesRemaining == 0 {
		return exception.ErrGroupHamyarQuota
	}
	return nil
}
