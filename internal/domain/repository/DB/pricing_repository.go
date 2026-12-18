package DB

import (
	"context"

	"github.com/Doratou/Backend/internal/domain/entity"
)

type PricingRepository interface {
	Settings(ctx context.Context, lock bool) (entity.PricingSettings, error)
	UpdatePremium(ctx context.Context, tariff entity.PremiumTariff) error
	UpdateAllowances(ctx context.Context, allowances entity.PricingAllowances) error
	ListPackages(ctx context.Context) ([]entity.TokenPackage, error)
	FindActivePackage(ctx context.Context, id string) (entity.TokenPackage, error)
	ReplacePackages(ctx context.Context, version int64, packages []entity.TokenPackage) error
}
