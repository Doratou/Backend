package postgres

import (
	"context"
	"errors"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type pricingRepository struct{ db database.Database }

func NewPricingRepository(db database.Database) domainDB.PricingRepository {
	return &pricingRepository{db: db}
}

func (r *pricingRepository) getDB(ctx context.Context) *gorm.DB {
	return database.ExtractTrxOrDB(ctx, r.db).GetGormDB().WithContext(ctx)
}

func (r *pricingRepository) Settings(ctx context.Context, lock bool) (entity.PricingSettings, error) {
	var settings entity.PricingSettings
	db := r.getDB(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "SHARE"})
	}
	if err := db.First(&settings, 1).Error; err != nil {
		return settings, exception.Wrap(exception.ErrInternal, err)
	}
	return settings, nil
}

func (r *pricingRepository) UpdatePremium(ctx context.Context, tariff entity.PremiumTariff) error {
	err := r.getDB(ctx).Model(&entity.PricingSettings{}).Where("id = 1").
		Where("(base_tokens, seat_day_tokens, storage_step_tokens, hamyar_tokens, discount_start_tokens, discount_full_at_tokens, max_discount_percent) IS DISTINCT FROM (?, ?, ?, ?, ?, ?, ?)",
			tariff.BaseTokens, tariff.SeatDayTokens, tariff.StorageStepTokens, tariff.HamyarTokens,
			tariff.DiscountStartTokens, tariff.DiscountFullAtTokens, tariff.MaxDiscountPercent).
		Updates(map[string]any{
			"base_tokens": tariff.BaseTokens, "seat_day_tokens": tariff.SeatDayTokens,
			"storage_step_tokens": tariff.StorageStepTokens, "hamyar_tokens": tariff.HamyarTokens,
			"discount_start_tokens": tariff.DiscountStartTokens, "discount_full_at_tokens": tariff.DiscountFullAtTokens,
			"max_discount_percent": tariff.MaxDiscountPercent,
			"pricing_version":      gorm.Expr("pricing_version + 1"),
		}).Error
	return pricingPersistenceError(err)
}

func (r *pricingRepository) UpdateAllowances(ctx context.Context, allowances entity.PricingAllowances) error {
	err := r.getDB(ctx).Model(&entity.PricingSettings{}).Where("id = 1").Updates(map[string]any{
		"profile_reward_tokens": allowances.ProfileRewardTokens,
		"free_storage_mib":      allowances.FreeStorageMiB,
		"initial_hamyar_uses":   allowances.InitialHamyarUses,
		"pricing_version":       gorm.Expr("pricing_version + CASE WHEN initial_hamyar_uses <> ? THEN 1 ELSE 0 END", allowances.InitialHamyarUses),
	}).Error
	return pricingPersistenceError(err)
}

func (r *pricingRepository) ListPackages(ctx context.Context) ([]entity.TokenPackage, error) {
	packages := make([]entity.TokenPackage, 0)
	err := r.getDB(ctx).Where("deleted_at IS NULL").Order("token_amount, id").Find(&packages).Error
	return packages, pricingPersistenceError(err)
}

func (r *pricingRepository) FindActivePackage(ctx context.Context, id string) (entity.TokenPackage, error) {
	var pkg entity.TokenPackage
	err := r.getDB(ctx).Where("id = ? AND deleted_at IS NULL AND is_active", id).Take(&pkg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pkg, exception.ErrWalletInvalidPurchase
	}
	return pkg, pricingPersistenceError(err)
}

// ReplacePackages serializes catalog updates, retaining historical IDs and soft-deleted rows.
func (r *pricingRepository) ReplacePackages(ctx context.Context, version int64, packages []entity.TokenPackage) error {
	err := r.getDB(ctx).Transaction(func(tx *gorm.DB) error {
		var settings entity.PricingSettings
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&settings, 1).Error; err != nil {
			return err
		}
		if settings.PackagesVersion != version {
			return exception.ErrPricingConflict
		}
		var current []entity.TokenPackage
		if err := tx.Where("deleted_at IS NULL").Find(&current).Error; err != nil {
			return err
		}
		existing := make(map[string]bool, len(current))
		for _, pkg := range current {
			existing[pkg.ID] = true
		}
		// Temporarily retire rows so quantities and the popular designation can be swapped atomically.
		if err := tx.Model(&entity.TokenPackage{}).Where("deleted_at IS NULL").Update("deleted_at", gorm.Expr("CURRENT_TIMESTAMP")).Error; err != nil {
			return err
		}
		for _, pkg := range packages {
			if pkg.ID == "" {
				return exception.ErrPricingInvalid
			}
			if !existing[pkg.ID] {
				if err := tx.Create(&pkg).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Model(&entity.TokenPackage{}).Where("id = ?", pkg.ID).Updates(map[string]any{
				"token_amount": pkg.TokenAmount, "discount_percent": pkg.DiscountPercent,
				"is_active": pkg.IsActive, "is_popular": pkg.IsPopular, "deleted_at": nil,
			}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&settings).Update("packages_version", gorm.Expr("packages_version + 1")).Error
	})
	return pricingPersistenceError(err)
}

func pricingPersistenceError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *exception.AppError
	if errors.As(err, &appErr) {
		return err
	}
	return exception.Wrap(exception.ErrInternal, err)
}
