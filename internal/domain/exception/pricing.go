package exception

import "net/http"

var (
	ErrPricingInvalid         = &AppError{Code: "PRICING_INVALID", Message: "provide valid pricing settings and package configurations", HTTPStatus: http.StatusBadRequest}
	ErrPricingConflict        = &AppError{Code: "PRICING_CONFLICT", Message: "pricing packages changed; reload settings before saving", HTTPStatus: http.StatusConflict}
	ErrPricingPackageNotFound = &AppError{Code: "PRICING_PACKAGE_NOT_FOUND", Message: "token package not found", HTTPStatus: http.StatusNotFound}
	ErrTokenPriceNotDefiend   = &AppError{Code: "TOKEN_PRICE_NOT_DEFIEND", Message: "token price not defiend", HTTPStatus: http.StatusInternalServerError}
	ErrTokenPriceConflict     = &AppError{Code: "TOKEN_PRICE_CONFLICT", Message: "token price changed; reload before saving", HTTPStatus: http.StatusConflict}
)
