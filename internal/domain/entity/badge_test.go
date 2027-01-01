package entity_test

import (
	"testing"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
)

func TestBadgeCatalogCompletenessAndValidity(t *testing.T) {
	badges := entity.BadgeCatalogDefinitions()
	if len(badges) != 9 {
		t.Fatalf("expected 9 permanent badges, got %d", len(badges))
	}
	seenBadges := make(map[enum.BadgeKey]struct{}, len(badges))
	for _, b := range badges {
		if !b.Key.IsValid() {
			t.Fatalf("invalid badge key in catalog: %q", b.Key)
		}
		if b.TitleFA == "" || b.CriteriaFA == "" {
			t.Fatalf("badge %q is missing Persian copy", b.Key)
		}
		if _, dup := seenBadges[b.Key]; dup {
			t.Fatalf("duplicate badge key in catalog: %q", b.Key)
		}
		seenBadges[b.Key] = struct{}{}
		if !(0 < b.Thresholds.Bronze && b.Thresholds.Bronze < b.Thresholds.Silver && b.Thresholds.Silver < b.Thresholds.Gold && b.Thresholds.Gold < b.Thresholds.Diamond) {
			t.Fatalf("badge %q thresholds must strictly increase: %+v", b.Key, b.Thresholds)
		}
		if _, ok := entity.FindBadgeDefinition(b.Key); !ok {
			t.Fatalf("FindBadgeDefinition(%q) returned false", b.Key)
		}
	}

	awards := entity.GroupAwardCatalogDefinitions()
	if len(awards) != 8 {
		t.Fatalf("expected 8 group awards, got %d", len(awards))
	}
	seenAwards := make(map[enum.GroupAwardKey]struct{}, len(awards))
	for _, a := range awards {
		if !a.Key.IsValid() {
			t.Fatalf("invalid award key in catalog: %q", a.Key)
		}
		if a.TitleFA == "" || a.CriteriaFA == "" || a.MinimumEligibilityFA == "" {
			t.Fatalf("award %q is missing Persian copy", a.Key)
		}
		if _, dup := seenAwards[a.Key]; dup {
			t.Fatalf("duplicate award key in catalog: %q", a.Key)
		}
		seenAwards[a.Key] = struct{}{}
		if _, ok := entity.FindGroupAwardDefinition(a.Key); !ok {
			t.Fatalf("FindGroupAwardDefinition(%q) returned false", a.Key)
		}
	}
}

func TestEvaluateBadgeTierAndNextTier(t *testing.T) {
	cases := []struct {
		key           enum.BadgeKey
		count         int64
		wantTier      enum.BadgeTier
		wantNext      enum.BadgeTier
		wantThreshold int64
		wantHasNext   bool
	}{
		{enum.BadgeKeyGroupRegular, -1, enum.BadgeTierNone, enum.BadgeTierBronze, 10, true},
		{enum.BadgeKeyGroupRegular, 0, enum.BadgeTierNone, enum.BadgeTierBronze, 10, true},
		{enum.BadgeKeyGroupRegular, 9, enum.BadgeTierNone, enum.BadgeTierBronze, 10, true},
		{enum.BadgeKeyGroupRegular, 10, enum.BadgeTierBronze, enum.BadgeTierSilver, 35, true},
		{enum.BadgeKeyGroupRegular, 34, enum.BadgeTierBronze, enum.BadgeTierSilver, 35, true},
		{enum.BadgeKeyGroupRegular, 35, enum.BadgeTierSilver, enum.BadgeTierGold, 150, true},
		{enum.BadgeKeyGroupRegular, 150, enum.BadgeTierGold, enum.BadgeTierDiamond, 750, true},
		{enum.BadgeKeyGroupRegular, 750, enum.BadgeTierDiamond, "", 0, false},
		{enum.BadgeKeyGroupRegular, 1000, enum.BadgeTierDiamond, "", 0, false},
		{enum.BadgeKeyLuckyWinner, 15, enum.BadgeTierBronze, enum.BadgeTierSilver, 50, true},
		{enum.BadgeKeyGalleryPhotographer, 2000, enum.BadgeTierGold, enum.BadgeTierDiamond, 12000, true},
	}
	for _, tc := range cases {
		got := entity.EvaluateBadgeTier(tc.key, tc.count)
		if got != tc.wantTier {
			t.Fatalf("EvaluateBadgeTier(%s, %d) = %s, want %s", tc.key, tc.count, got, tc.wantTier)
		}
		next, threshold, hasNext := entity.NextBadgeTier(tc.key, got)
		if next != tc.wantNext || threshold != tc.wantThreshold || hasNext != tc.wantHasNext {
			t.Fatalf("NextBadgeTier(%s, %s) = (%q, %d, %v), want (%q, %d, %v)", tc.key, got, next, threshold, hasNext, tc.wantNext, tc.wantThreshold, tc.wantHasNext)
		}
	}

	if got := entity.EvaluateBadgeTier(enum.BadgeKey("UNKNOWN"), 10); got != enum.BadgeTierNone {
		t.Fatalf("expected NONE for unknown key, got %s", got)
	}
	if _, _, ok := entity.NextBadgeTier(enum.BadgeKey("UNKNOWN"), enum.BadgeTierNone); ok {
		t.Fatal("expected false for unknown key in NextBadgeTier")
	}
}

func TestBadgeTierRankOrdering(t *testing.T) {
	tiers := []enum.BadgeTier{
		enum.BadgeTierNone,
		enum.BadgeTierBronze,
		enum.BadgeTierSilver,
		enum.BadgeTierGold,
		enum.BadgeTierDiamond,
	}
	for i := 1; i < len(tiers); i++ {
		if tiers[i].Rank() <= tiers[i-1].Rank() {
			t.Fatalf("tier %s rank (%d) must exceed %s rank (%d)", tiers[i], tiers[i].Rank(), tiers[i-1], tiers[i-1].Rank())
		}
	}
}
