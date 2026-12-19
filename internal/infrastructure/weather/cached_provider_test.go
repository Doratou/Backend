package weather

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/dto"
)

type stubWeatherProvider struct {
	calls atomic.Int32
}

func (s *stubWeatherProvider) Forecast(_ context.Context, lat, lng float64, _, _ string) (*dto.WeatherForecastResponse, error) {
	s.calls.Add(1)
	time.Sleep(30 * time.Millisecond)
	return &dto.WeatherForecastResponse{
		Latitude:  lat,
		Longitude: lng,
		Daily: dto.WeatherDaily{
			Time:           []string{"2026-12-20"},
			TemperatureMin: []float64{5},
			TemperatureMax: []float64{15},
		},
	}, nil
}

func TestCachedWeatherProvider_SingleflightCoalescesConcurrentMisses(t *testing.T) {
	upstream := &stubWeatherProvider{}
	provider := NewCachedWeatherProvider(upstream, nil)

	const goroutines = 15
	var wg sync.WaitGroup
	wg.Add(goroutines)
	errs := make([]error, goroutines)
	results := make([]*dto.WeatherForecastResponse, goroutines)

	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = provider.Forecast(context.Background(), 35.6892, 51.3890, "2026-12-20", "2026-12-21")
		}(i)
	}
	wg.Wait()

	if got := upstream.calls.Load(); got != 1 {
		t.Fatalf("upstream Forecast calls = %d, want 1", got)
	}
	for i := range goroutines {
		if errs[i] != nil {
			t.Fatalf("goroutine %d unexpected err: %v", i, errs[i])
		}
		if results[i] == nil || len(results[i].Daily.Time) != 1 {
			t.Fatalf("goroutine %d invalid result: %+v", i, results[i])
		}
	}
}
