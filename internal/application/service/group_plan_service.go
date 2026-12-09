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
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/google/uuid"
)

const (
	premiumQuoteTTL         = 5 * time.Minute
	groupSettlementDuration = 7 * 24 * time.Hour
	initialPremiumTokens    = 10
	premiumStorageTokens    = 5
	premiumHamyarTokens     = 3
	premiumPricingVersion   = 1
	mebibyte                = 1 << 20
)

type GroupPlanService struct {
	repo     domainDB.GroupPlanRepository
	groups   domainDB.GroupRepository
	users    domainDB.UserRepository
	wallet   domainDB.WalletRepository
	balances domainDB.FinancialReportRepository
	trx      database.TrxManager
}

func NewGroupPlanService(repo domainDB.GroupPlanRepository, groups domainDB.GroupRepository, users domainDB.UserRepository, wallet domainDB.WalletRepository, balances domainDB.FinancialReportRepository, trx database.TrxManager) *GroupPlanService {
	return &GroupPlanService{repo: repo, groups: groups, users: users, wallet: wallet, balances: balances, trx: trx}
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
	var premiumUntil *time.Time
	var hamyarUses int64
	if group.IsPremiumAt(now) {
		plan = enum.GroupPlanPremium
		premiumUntil = group.PremiumUntil
		hamyarUses = group.HamyarUsesRemaining
		if group.PremiumMemberLimit > 0 {
			limit = group.PremiumMemberLimit
		}
	}
	return dto.GroupPlanResponse{
		GroupID: group.ID, Status: group.Status, Plan: plan,
		PremiumUntil: premiumUntil, SettlementDeadlineAt: group.SettlementDeadlineAt,
		ActiveMembers: usage.ActiveMembers, MemberLimit: limit,
		StorageLimitBytes:           entity.GroupBaseStorageBytes + group.PremiumStorageBytes,
		StorageUsedBytes:            usage.StorageUsedBytes,
		SettlementReceiptLimitBytes: group.SettlementReceiptLimitBytes,
		SettlementReceiptUsedBytes:  usage.SettlementReceiptUsedBytes,
		HamyarUsesRemaining:         hamyarUses,
		CanManage:                   group.CreatedByUserID == viewerID && group.IsActive(),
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
		if !group.IsActive() {
			return exception.ErrGroupInactive
		}
		if err := s.expirePremium(tx, group, now); err != nil {
			return err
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
		price.ResultingPlan = groupPlanResponse(&projected, usage, userID, now)
		response = price
		return nil
	})
	return &response, err
}

func premiumPrice(group *entity.Group, usage domainDB.GroupPlanUsage, req dto.GroupPremiumQuoteRequest, now time.Time) (entity.GroupPremiumQuote, dto.GroupPremiumQuoteResponse, error) {
	quote := entity.GroupPremiumQuote{}
	price := dto.GroupPremiumQuoteResponse{}
	if req.ExtraDays < 0 || req.ExtraDays > entity.PremiumMaxDays ||
		req.ExtraStorageMiB < 0 || req.ExtraStorageMiB > entity.PremiumStorageLimitGiB*1024 || req.ExtraStorageMiB%entity.PremiumStorageStepMiB != 0 ||
		req.ExtraStorageGiB < 0 || req.ExtraStorageGiB > entity.PremiumStorageLimitGiB || req.ExtraStorageGiB > 0 && req.ExtraStorageMiB > 0 ||
		req.ExtraHamyarUses < 0 || req.ExtraHamyarUses > math.MaxInt32 {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	initial := group.PremiumUntil == nil
	limit := group.PremiumMemberLimit
	if req.MemberLimit != nil {
		limit = *req.MemberLimit
	}
	if limit < max(usage.ActiveMembers, 1) || limit < group.PremiumMemberLimit || limit > entity.PremiumMaxMembers ||
		(initial && (req.ExtraDays == 0 || req.ExtraHamyarUses > 0)) {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	quote.MemberLimit, quote.ExtraDays = limit, req.ExtraDays
	storageMiB := req.ExtraStorageMiB + req.ExtraStorageGiB*1024
	quote.AddedStorageBytes = storageMiB * mebibyte
	quote.AddedHamyarUses = req.ExtraHamyarUses
	const maxStorageBytes = entity.PremiumStorageLimitGiB * entity.GroupStoragePurchaseBytes
	storageLimit := entity.GroupBaseStorageBytes + group.PremiumStorageBytes
	if quote.AddedStorageBytes > 0 && quote.AddedStorageBytes > maxStorageBytes-storageLimit ||
		quote.AddedHamyarUses > math.MaxInt64-group.HamyarUsesRemaining ||
		usage.StorageUsedBytes > storageLimit+quote.AddedStorageBytes {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	var remainingDays int64
	if initial {
		price.BaseTokens = initialPremiumTokens
	} else {
		const dayMicroseconds = int64(24 * time.Hour / time.Microsecond)
		remainingMicroseconds := max(group.PremiumUntil.UnixMicro()-now.UnixMicro(), 1)
		remainingDays = (remainingMicroseconds + dayMicroseconds - 1) / dayMicroseconds
	}
	if req.ExtraDays > 0 && remainingDays+req.ExtraDays > entity.PremiumMaxDays {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	extraSeats := limit - group.PremiumMemberLimit
	price.CapacityTokens = limit*req.ExtraDays + extraSeats*remainingDays
	price.CapacityTenthsOfToken = price.CapacityTokens * 10
	price.StorageTokens = premiumStorageTokens * ((storageMiB + entity.PremiumStorageStepMiB - 1) / entity.PremiumStorageStepMiB)
	price.HamyarTokens = premiumHamyarTokens * req.ExtraHamyarUses
	discountable := price.BaseTokens + price.CapacityTokens + price.StorageTokens
	price.SubtotalTokens = discountable + price.HamyarTokens
	price.PriceTokens = (discountable*premiumPricePercent(discountable)+99)/100 + price.HamyarTokens
	price.DiscountTokens = price.SubtotalTokens - price.PriceTokens
	quote.PriceTokens = price.PriceTokens
	if quote.PriceTokens <= 0 {
		return quote, price, exception.ErrPremiumInvalidSelection
	}
	return quote, price, nil
}

func premiumPricePercent(subtotal int64) int64 {
	if subtotal < 20 {
		return 100
	}
	return max(90-5*((subtotal-20)/10), 70)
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
		if !group.IsActive() {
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
		response = dto.GroupPremiumPurchaseResponse{Plan: groupPlanResponse(group, usage, userID, now), WalletTransaction: walletTransactionResponse(transaction)}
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
	if !group.IsActive() || group.PremiumUntil == nil || !group.IsPremiumAt(time.Now()) || group.HamyarUsesRemaining == 0 {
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
	if !group.IsActive() || group.PremiumUntil == nil || !group.IsPremiumAt(time.Now()) || group.HamyarUsesRemaining == 0 {
		return exception.ErrGroupHamyarQuota
	}
	return nil
}
