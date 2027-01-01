package service

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"github.com/google/uuid"
)

type AdminPricingService struct {
	repo   domainDB.PricingRepository
	prices domainDB.TokenPriceRepository
	read   database.TrxManager
	write  database.TrxManager
}

func NewAdminPricingService(repo domainDB.PricingRepository, prices domainDB.TokenPriceRepository, read, write database.TrxManager) *AdminPricingService {
	return &AdminPricingService{repo: repo, prices: prices, read: read, write: write}
}

func (s *AdminPricingService) Get(ctx context.Context) (*dto.AdminPricingResponse, error) {
	var response dto.AdminPricingResponse
	err := s.read.WithTransaction(ctx, func(tx context.Context) error {
		settings, price, packages, err := s.load(tx)
		if err != nil {
			return err
		}
		response = pricingResponse(settings, price, packages)
		return nil
	})
	return &response, err
}

func (s *AdminPricingService) load(ctx context.Context) (entity.PricingSettings, *entity.TokenPrice, []entity.TokenPackage, error) {
	settings, err := s.repo.Settings(ctx, false)
	if err != nil {
		return settings, nil, nil, err
	}
	price, err := s.prices.CurrentPrice(ctx)
	if err != nil {
		return settings, nil, nil, err
	}
	if !validBaseTokenPrice(price.PriceToman) {
		return settings, nil, nil, exception.ErrWalletPriceUnavailable
	}
	packages, err := s.repo.ListPackages(ctx)
	return settings, price, packages, err
}

func validBaseTokenPrice(price int64) bool {
	return price > 0 && price <= math.MaxInt64/entity.WalletMaxTokens
}

func pricingResponse(settings entity.PricingSettings, price *entity.TokenPrice, packages []entity.TokenPackage) dto.AdminPricingResponse {
	result := dto.AdminPricingResponse{
		TokenPriceToman: price.PriceToman, TokenPriceVersion: price.Version, PriceUpdatedAt: price.UpdatedAt,
		CustomMinTokens: entity.WalletMinTokens, CustomMaxTokens: entity.WalletMaxTokens,
		PackagesVersion: settings.PackagesVersion, SettingsUpdatedAt: settings.UpdatedAt,
		Premium: dto.PremiumTariffResponse{
			BaseTokens: settings.BaseTokens, SeatDayTokens: settings.SeatDayTokens,
			StorageStepTokens: settings.StorageStepTokens, HamyarTokens: settings.HamyarTokens,
			DiscountStartTokens: settings.DiscountStartTokens, DiscountFullAtTokens: settings.DiscountFullAtTokens,
			MaxDiscountPercent: settings.MaxDiscountPercent,
		},
		Allowances: dto.PricingAllowancesResponse{
			ProfileRewardTokens: settings.ProfileRewardTokens, FreeStorageMiB: settings.FreeStorageMiB,
			InitialHamyarUses: settings.InitialHamyarUses,
		},
		Packages: make([]dto.AdminTokenPackageResponse, 0, len(packages)),
	}
	for _, pkg := range packages {
		result.Packages = append(result.Packages, dto.AdminTokenPackageResponse{
			WalletPackageResponse: dto.WalletPackageResponse{
				ID: pkg.ID, TokenAmount: pkg.TokenAmount, DiscountPercent: pkg.DiscountPercent,
				AmountToman: walletAmount(price.PriceToman, pkg), IsPopular: pkg.IsPopular,
			}, IsActive: pkg.IsActive,
		})
	}
	return result
}

func validatedPremiumTariff(req dto.SavePremiumTariffRequest) (entity.PremiumTariff, error) {
	if req.BaseTokens == nil || req.SeatDayTokens == nil || req.StorageStepTokens == nil || req.HamyarTokens == nil ||
		req.DiscountStartTokens == nil || req.DiscountFullAtTokens == nil || req.MaxDiscountPercent == nil {
		return entity.PremiumTariff{}, exception.ErrPricingInvalid
	}
	tariff := entity.PremiumTariff{
		BaseTokens: *req.BaseTokens, SeatDayTokens: *req.SeatDayTokens,
		StorageStepTokens: *req.StorageStepTokens, HamyarTokens: *req.HamyarTokens,
		DiscountStartTokens: *req.DiscountStartTokens, DiscountFullAtTokens: *req.DiscountFullAtTokens,
		MaxDiscountPercent: *req.MaxDiscountPercent,
	}
	if tariff.BaseTokens <= 0 || tariff.SeatDayTokens <= 0 || tariff.StorageStepTokens <= 0 || tariff.HamyarTokens <= 0 ||
		tariff.DiscountStartTokens < 0 || tariff.DiscountFullAtTokens <= tariff.DiscountStartTokens ||
		tariff.MaxDiscountPercent < 0 || tariff.MaxDiscountPercent > 99 {
		return tariff, exception.ErrPricingInvalid
	}
	// The standard preview must be representable at the configured tariff.
	if _, err := pricingSample(tariff, defaultPricingSample()); err != nil {
		return tariff, exception.ErrPricingInvalid
	}
	return tariff, nil
}

func (s *AdminPricingService) SavePremium(ctx context.Context, req dto.SavePremiumTariffRequest) (*dto.AdminPricingResponse, error) {
	tariff, err := validatedPremiumTariff(req)
	if err != nil {
		return nil, err
	}
	return s.save(ctx, "admin.pricing.premium_saved", func(tx context.Context) error {
		return s.repo.UpdatePremium(tx, tariff)
	})
}

func (s *AdminPricingService) SaveAllowances(ctx context.Context, req dto.SavePricingAllowancesRequest) (*dto.AdminPricingResponse, error) {
	if req.ProfileRewardTokens == nil || req.FreeStorageMiB == nil || req.InitialHamyarUses == nil ||
		*req.ProfileRewardTokens <= 0 || *req.FreeStorageMiB < 0 || *req.FreeStorageMiB > math.MaxInt64/mebibyte || *req.InitialHamyarUses < 0 {
		return nil, exception.ErrPricingInvalid
	}
	allowances := entity.PricingAllowances{
		ProfileRewardTokens: *req.ProfileRewardTokens, FreeStorageMiB: *req.FreeStorageMiB,
		InitialHamyarUses: *req.InitialHamyarUses,
	}
	return s.save(ctx, "admin.pricing.allowances_saved", func(tx context.Context) error {
		return s.repo.UpdateAllowances(tx, allowances)
	})
}

// preparePackages validates the full draft catalog. A newly selected popular
// package supersedes the old one. A quantity edit creates a new offer identity.
func preparePackages(inputs []dto.TokenPackageInput, current []entity.TokenPackage, assignIDs bool) ([]entity.TokenPackage, error) {
	if inputs == nil || len(inputs) > entity.WalletMaxTokens {
		return nil, exception.ErrPricingInvalid
	}
	existing := make(map[string]entity.TokenPackage, len(current))
	for _, pkg := range current {
		existing[pkg.ID] = pkg
	}
	seenIDs := make(map[string]bool, len(inputs))
	seenQuantities := make(map[int64]bool, len(inputs))
	packages := make([]entity.TokenPackage, 0, len(inputs))
	oldPopular, newPopular := -1, -1
	for _, input := range inputs {
		if input.TokenAmount < entity.WalletMinTokens || input.TokenAmount > entity.WalletMaxTokens ||
			input.DiscountPercent == nil || *input.DiscountPercent < 0 || *input.DiscountPercent > 99 ||
			input.IsActive == nil || input.IsPopular == nil || seenQuantities[input.TokenAmount] {
			return nil, exception.ErrPricingInvalid
		}
		seenQuantities[input.TokenAmount] = true
		old, found := existing[input.ID]
		if input.ID != "" {
			if !found {
				return nil, exception.ErrPricingPackageNotFound
			}
			if seenIDs[input.ID] {
				return nil, exception.ErrPricingInvalid
			}
			seenIDs[input.ID] = true
		}
		pkg := entity.TokenPackage{ID: input.ID, TokenAmount: input.TokenAmount,
			DiscountPercent: *input.DiscountPercent, IsActive: *input.IsActive, IsPopular: *input.IsPopular && *input.IsActive}
		if pkg.IsPopular {
			if old.IsPopular {
				oldPopular = len(packages)
			} else {
				if newPopular >= 0 {
					return nil, exception.ErrPricingInvalid
				}
				newPopular = len(packages)
			}
		}
		if assignIDs && (!found || old.TokenAmount != input.TokenAmount) {
			pkg.ID = strings.ReplaceAll(uuid.NewString(), "-", "")
		}
		packages = append(packages, pkg)
	}
	if oldPopular >= 0 && newPopular >= 0 {
		packages[oldPopular].IsPopular = false
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].TokenAmount < packages[j].TokenAmount })
	return packages, nil
}

func (s *AdminPricingService) SavePackages(ctx context.Context, req dto.SaveTokenPackagesRequest) (*dto.AdminPricingResponse, error) {
	var packages []entity.TokenPackage
	err := s.read.WithTransaction(ctx, func(tx context.Context) error {
		settings, err := s.repo.Settings(tx, false)
		if err != nil {
			return err
		}
		if req.PackagesVersion != settings.PackagesVersion {
			return exception.ErrPricingConflict
		}
		current, err := s.repo.ListPackages(tx)
		if err != nil {
			return err
		}
		packages, err = preparePackages(req.Packages, current, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.save(ctx, "admin.pricing.packages_saved", func(tx context.Context) error {
		return s.repo.ReplacePackages(tx, req.PackagesVersion, packages)
	})
}

func (s *AdminPricingService) save(ctx context.Context, event string, update func(context.Context) error) (*dto.AdminPricingResponse, error) {
	var response dto.AdminPricingResponse
	err := s.write.WithTransaction(ctx, func(tx context.Context) error {
		if err := update(tx); err != nil {
			return err
		}
		settings, price, packages, err := s.load(tx)
		if err != nil {
			return err
		}
		response = pricingResponse(settings, price, packages)
		return nil
	})
	if err == nil {
		domainlogger.FromContext(ctx).Info(ctx, "admin pricing settings saved",
			domainlogger.String("event", event), domainlogger.Int("package_count", len(response.Packages)),
			domainlogger.Any("packages_version", response.PackagesVersion), domainlogger.Any("settings_updated_at", response.SettingsUpdatedAt))
	}
	return &response, err
}

func defaultPricingSample() dto.PremiumPricingSample {
	return dto.PremiumPricingSample{MemberCount: 10, Days: 4, ExtraStorageMiB: 200}
}

func pricingSample(tariff entity.PremiumTariff, input dto.PremiumPricingSample) (dto.PremiumPricingPreview, error) {
	if input.MemberCount <= 0 || input.Days <= 0 || input.ExtraStorageMiB < 0 || input.ExtraStorageMiB%entity.PremiumStorageStepMiB != 0 ||
		input.ExtraStorageMiB > math.MaxInt64/mebibyte {
		return dto.PremiumPricingPreview{}, exception.ErrPricingInvalid
	}
	seatDays, err := premiumSeatDays(input.MemberCount, input.Days, 0, 0)
	if err != nil {
		return dto.PremiumPricingPreview{}, err
	}
	price, err := calculatePremiumTariff(tariff, tariff.BaseTokens, seatDays, input.ExtraStorageMiB/entity.PremiumStorageStepMiB, 0)
	if err != nil {
		return dto.PremiumPricingPreview{}, err
	}
	return dto.PremiumPricingPreview{
		Sample: input, BaseTokens: price.BaseTokens, CapacityTokens: price.CapacityTokens, StorageTokens: price.StorageTokens,
		SubtotalTokens: price.SubtotalTokens, DiscountTokens: price.DiscountTokens, PriceTokens: price.PriceTokens,
		DiscountPercent: 100 * float64(price.DiscountTokens) / float64(price.SubtotalTokens),
	}, nil
}

func (s *AdminPricingService) Preview(ctx context.Context, req dto.AdminPricingPreviewRequest) (*dto.AdminPricingPreviewResponse, error) {
	var response dto.AdminPricingPreviewResponse
	err := s.read.WithTransaction(ctx, func(tx context.Context) error {
		settings, price, packages, err := s.load(tx)
		if err != nil {
			return err
		}
		response.Before = pricingResponse(settings, price, packages)
		sample := defaultPricingSample()
		if req.Sample != nil {
			sample = *req.Sample
		}
		response.PremiumBefore, err = pricingSample(settings.PremiumTariff, sample)
		if err != nil {
			return err
		}
		if req.PriceToman != nil {
			if !validBaseTokenPrice(*req.PriceToman) {
				return exception.ErrPricingInvalid
			}
			price.PriceToman = *req.PriceToman
		}
		if req.Premium != nil {
			settings.PremiumTariff, err = validatedPremiumTariff(*req.Premium)
			if err != nil {
				return err
			}
		}
		if req.Packages != nil {
			packages, err = preparePackages(*req.Packages, packages, false)
			if err != nil {
				return err
			}
		}
		response.After = pricingResponse(settings, price, packages)
		response.PremiumAfter, err = pricingSample(settings.PremiumTariff, sample)
		return err
	})
	return &response, err
}
