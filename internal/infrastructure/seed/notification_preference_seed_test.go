package seed

import (
	"context"
	"testing"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/domain/broker/payload"
)

func TestBuildNotificationPreferenceSeedSets_ValidAndMixed(t *testing.T) {
	matinSet, adminSet := buildNotificationPreferenceSeedSets()

	for _, set := range []userPreferenceSeedSet{matinSet, adminSet} {
		var enabledCount, disabledCount int
		seen := make(map[string]bool)
		for _, spec := range set.Specs {
			if !spec.Platform.IsValid() || !spec.Event.IsValid() {
				t.Fatalf("%s has invalid platform/event: %+v", set.Label, spec)
			}
			if !payload.IsEventToggleableOnPlatform(spec.Platform, spec.Event) {
				t.Fatalf("%s contains non-toggleable preference (%s, %s)", set.Label, spec.Platform, spec.Event)
			}
			key := string(spec.Platform) + ":" + string(spec.Event)
			if seen[key] {
				t.Fatalf("%s contains duplicate preference key %s", set.Label, key)
			}
			seen[key] = true
			if spec.Enabled {
				enabledCount++
			} else {
				disabledCount++
			}
		}
		if enabledCount == 0 || disabledCount == 0 {
			t.Fatalf("%s must have both enabled and disabled seeds, got enabled=%d disabled=%d", set.Label, enabledCount, disabledCount)
		}
	}
}

func TestSeedNotificationPreferences_NilDB(t *testing.T) {
	if err := SeedNotificationPreferences(context.Background(), nil, bootstrap.SeedConfig{}); err != nil {
		t.Fatalf("expected nil-DB call to be a no-op, got %v", err)
	}
}
