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
	"github.com/Doratou/Backend/internal/domain/groupadmin"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/google/uuid"
)

const (
	premiumQuoteTTL         = 5 * time.Minute
	groupSettlementDuration = 7 * 24 * time.Hour
	mebibyte                = 1 << 20
)

type GroupPlanService struct {
	repo     domainDB.GroupPlanRepository
	groups   domainDB.GroupRepository
	users    domainDB.UserRepository
	wallet   domainDB.WalletRepository
	prices   domainDB.TokenPriceRepository
	pricing  domainDB.PricingRepository
	expenses domainDB.ExpenseRepository
	balances domainDB.FinancialReportRepository
	trx      database.TrxManager
	eventPub event.Publisher
	log      domainlogger.Logger
}

func NewGroupPlanService(repo domainDB.GroupPlanRepository, groups domainDB.GroupRepository, users domainDB.UserRepository, wallet domainDB.WalletRepository, prices domainDB.TokenPriceRepository, pricing domainDB.PricingRepository, expenses domainDB.ExpenseRepository, balances domainDB.FinancialReportRepository, trx database.TrxManager, eventPub event.Publisher, logs ...domainlogger.Logger) *GroupPlanService {
	var log domainlogger.Logger
	if len(logs) > 0 {
		log = logs[0]
	}
	event.Register(eventPub,
		event.SettlementDebtReminderDue{},
		event.SettlementReviewReminderDue{},
		event.GroupClosed{},
	)
	return &GroupPlanService{repo: repo, groups: groups, users: users, wallet: wallet, prices: prices, pricing: pricing, expenses: expenses, balances: balances, trx: trx, eventPub: eventPub, log: domainlogger.OrNop(log)}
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
	if !ownerOnly && groupadmin.Allows(ctx, userID, groupID, groupadmin.Read) {
		if user.SystemRole != enum.UserRoleAdmin {
			return nil, exception.ErrForbiddenRole
		}
		return group, nil
	}
	if groupadmin.IsScoped(ctx) {
		return nil, exception.ErrForbiddenRole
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
			totalHamyar = group.InitialHamyarUses + usage.PaidHamyarUses
		}
	}
	canManage := group.CreatedByUserID == viewerID && group.IsActiveAt(now)
	return dto.GroupPlanResponse{
		GroupID: group.ID, OwnerUserID: group.CreatedByUserID, Status: group.Status, Plan: plan,
		PremiumUntil: group.PremiumUntil, SettlementDeadlineAt: group.SettlementDeadlineAt,
		PremiumStartedAt: usage.PremiumStartedAt, PremiumTotalDays: totalDays, PremiumRemainingDays: remainingDays,
		ActiveMembers: usage.ActiveMembers, MemberLimit: limit,
		StorageLimitBytes:           group.BaseStorageBytes + group.PremiumStorageBytes,
		StorageBaseBytes:            group.BaseStorageBytes,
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
		if groupadmin.Allows(tx, userID, groupID, groupadmin.Read) {
			response.CanUseHamyar, response.CanManage = false, false
		}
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
		settings, err := s.pricing.Settings(tx, true)
		if err != nil {
			return err
		}
		quote, price, err := premiumPrice(group, usage, req, now, settings)
		if err != nil {
			return err
		}
		quote.ID = uuid.NewString()
		quote.GroupID, quote.OwnerID, quote.PlanVersion = groupID, userID, group.PlanVersion
		quote.PricingVersion = settings.PricingVersion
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
		applyPremiumQuote(&projected, quote, now, settings.InitialHamyarUses)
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

func premiumPrice(group *entity.Group, usage domainDB.GroupPlanUsage, req dto.GroupPremiumQuoteRequest, now time.Time, settings entity.PricingSettings) (entity.GroupPremiumQuote, dto.GroupPremiumQuoteResponse, error) {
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
	if group.PremiumStorageBytes > math.MaxInt64-group.BaseStorageBytes {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	storageLimit := group.BaseStorageBytes + group.PremiumStorageBytes
	initialHamyar := group.InitialHamyarUses
	if initial {
		initialHamyar = settings.InitialHamyarUses
	}
	if quote.AddedStorageBytes > math.MaxInt64-storageLimit ||
		quote.AddedHamyarUses > math.MaxInt64-group.HamyarUsesRemaining ||
		quote.AddedHamyarUses > math.MaxInt64-initialHamyar-usage.PaidHamyarUses ||
		usage.StorageUsedBytes > storageLimit+quote.AddedStorageBytes {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	var remainingDays int64
	start := now
	if initial {
		price.BaseTokens = settings.BaseTokens
	} else {
		start = *group.PremiumUntil
		remainingDays = premiumDaysBetween(now, start)
	}
	lastDay := time.Date(9999, time.December, 31, 23, 59, 59, 999999000, time.UTC)
	if req.ExtraDays > (lastDay.Unix()-start.Unix())/86400 {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	seatDays, err := premiumSeatDays(limit, req.ExtraDays, quote.AddedMembers, remainingDays)
	if err != nil {
		return quote, price, err
	}
	storageSteps := (storageMiB + entity.PremiumStorageStepMiB - 1) / entity.PremiumStorageStepMiB
	price, err = calculatePremiumTariff(settings.PremiumTariff, price.BaseTokens, seatDays, storageSteps, req.ExtraHamyarUses)
	if err != nil {
		return quote, price, err
	}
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

// calculatePremiumTariff is shared by the purchase quote and the admin preview.
func calculatePremiumTariff(tariff entity.PremiumTariff, base, seatDays, storageSteps, hamyarUses int64) (dto.GroupPremiumQuoteResponse, error) {
	price := dto.GroupPremiumQuoteResponse{BaseTokens: base}
	if seatDays > math.MaxInt64/10/tariff.SeatDayTokens {
		return price, exception.ErrPremiumInvalidSelection
	}
	price.CapacityTokens = seatDays * tariff.SeatDayTokens
	price.CapacityTenthsOfToken = price.CapacityTokens * 10
	if price.CapacityTokens > math.MaxInt64-base {
		return price, exception.ErrPremiumInvalidSelection
	}
	remaining := math.MaxInt64 - base - price.CapacityTokens
	if storageSteps > remaining/tariff.StorageStepTokens {
		return price, exception.ErrPremiumInvalidSelection
	}
	price.StorageTokens = storageSteps * tariff.StorageStepTokens
	discountable := base + price.CapacityTokens + price.StorageTokens
	if hamyarUses > (math.MaxInt64-discountable)/tariff.HamyarTokens {
		return price, exception.ErrPremiumInvalidSelection
	}
	price.HamyarTokens = tariff.HamyarTokens * hamyarUses
	price.SubtotalTokens = discountable + price.HamyarTokens
	price.DiscountTokens = premiumDiscountTokens(discountable, tariff)
	price.PriceTokens = price.SubtotalTokens - price.DiscountTokens
	return price, nil
}

func premiumDiscountTokens(subtotal int64, tariff entity.PremiumTariff) int64 {
	const discountScale = 20.0
	if subtotal <= tariff.DiscountStartTokens {
		return 0
	}
	percent := tariff.MaxDiscountPercent
	maxDiscount := subtotal/100*percent + subtotal%100*percent/100
	if subtotal >= tariff.DiscountFullAtTokens {
		return maxDiscount
	}
	progress := -math.Expm1(-float64(subtotal-tariff.DiscountStartTokens) / discountScale)
	fullProgress := -math.Expm1(-float64(tariff.DiscountFullAtTokens-tariff.DiscountStartTokens) / discountScale)
	discount := float64(subtotal) * (float64(percent) / 100) * (progress / fullProgress)
	return min(int64(discount), maxDiscount)
}

func applyPremiumQuote(group *entity.Group, quote entity.GroupPremiumQuote, now time.Time, initialHamyarUses int64) {
	start := now
	if group.PremiumUntil == nil {
		group.InitialHamyarUses = initialHamyarUses
		group.HamyarUsesRemaining += initialHamyarUses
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
		settings, err := s.pricing.Settings(tx, true)
		if err != nil {
			return err
		}
		if !quote.ExpiresAt.After(now) || quote.PlanVersion != group.PlanVersion || quote.PricingVersion != settings.PricingVersion {
			return exception.ErrPremiumQuoteStale
		}
		usage, err := s.repo.Usage(tx, groupID)
		if err != nil {
			return err
		}
		if usage.ActiveMembers > quote.MemberLimit ||
			usage.StorageUsedBytes > group.BaseStorageBytes+group.PremiumStorageBytes+quote.AddedStorageBytes {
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
		applyPremiumQuote(group, *quote, now, settings.InitialHamyarUses)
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
	if err == nil && created {
		s.logger().Info(ctx, "premium purchase completed", domainlogger.String("event", "premium.purchase"), domainlogger.Int64("group_id", groupID), domainlogger.Int64("user_id", userID), domainlogger.Int64("wallet_transaction_id", response.WalletTransaction.ID), domainlogger.Int64("token_amount", response.WalletTransaction.TokenAmount))
	}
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

func (s *GroupPlanService) logger() domainlogger.Logger { return domainlogger.OrNop(s.log) }
