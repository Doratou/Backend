package adapter

import (
	"context"

	"github.com/Doratou/Backend/internal/application/dto"
)

type WeatherProvider interface {
	Forecast(ctx context.Context, latitude, longitude float64, startDate, endDate string) (*dto.WeatherForecastResponse, error)
}

// CachedWeatherProvider is optionally implemented by providers backed by a cache
// so callers can read cached forecasts without triggering an upstream API call.
type CachedWeatherProvider interface {
	CachedForecast(ctx context.Context, latitude, longitude float64, startDate, endDate string) (*dto.WeatherForecastResponse, bool, error)
}
