package scoring

import (
	"testing"

	"jokefactory/src/core/domain"
)

func TestUpgradeLegacyIdealProfile(t *testing.T) {
	old := domain.IdealProfile{
		domain.DimLength: "Short", domain.DimTopic: "Work", domain.DimComplexity: "Very simple",
		"HUMOR_STYLE": "Pun", "EDGINESS": "Clean", "STRUCTURE": "One-liner", domain.DimWordplay: "Light",
		"FRESHNESS": "Very topical", "SETUP_PAYOFF": "Quick", "CLARITY": "Clear", "ENERGY": "High",
	}
	got, upgraded := UpgradeLegacyIdealProfile(old)
	if !upgraded {
		t.Fatal("an eleven-dimension profile must report upgraded")
	}
	want := domain.IdealProfile{
		domain.DimLength: "Short", domain.DimTopic: "Work", domain.DimComplexity: "Simple",
		domain.DimWordplay: "Medium", domain.DimHumorStyle: "Pun",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v; want %v", got, want)
	}
	for d, c := range want {
		if got[d] != c {
			t.Fatalf("%s = %q; want %q (got %v)", d, got[d], c, got)
		}
	}
}

func TestUpgradeLegacyIdealProfileLeavesCurrentProfiles(t *testing.T) {
	cur := domain.IdealProfile{
		domain.DimLength: "Medium", domain.DimTopic: "Work", domain.DimComplexity: "Moderate",
		domain.DimWordplay: "Medium", domain.DimHumorStyle: "Irony",
	}
	got, upgraded := UpgradeLegacyIdealProfile(cur)
	if upgraded || len(got) != len(cur) {
		t.Fatalf("current profile changed: %v (upgraded %v)", got, upgraded)
	}
	if err := ValidateIdealProfile(got); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeLegacyIdealProfileDropsTimeliness(t *testing.T) {
	six := domain.IdealProfile{
		domain.DimLength: "Medium", domain.DimTopic: "Work", domain.DimComplexity: "Moderate",
		domain.DimWordplay: "Medium", "TIMELINESS": "Timeless",
	}
	got, upgraded := UpgradeLegacyIdealProfile(six)
	if !upgraded || len(got) != 5 || got[domain.DimHumorStyle] != DefaultHumorStyle {
		t.Fatalf("six-dimension profile: got %v (upgraded %v); want Timeliness dropped and the default Humor Style", got, upgraded)
	}
	if err := ValidateIdealProfile(got); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeLegacyIdealProfileFillsHumorStyle(t *testing.T) {
	five := domain.IdealProfile{
		domain.DimLength: "Medium", domain.DimTopic: "Work", domain.DimComplexity: "Moderate",
		domain.DimWordplay: "Medium",
	}
	got, upgraded := UpgradeLegacyIdealProfile(five)
	if !upgraded || got[domain.DimHumorStyle] != DefaultHumorStyle {
		t.Fatalf("five-dimension profile: got %v (upgraded %v); want Humor Style %q", got, upgraded, DefaultHumorStyle)
	}
	if err := ValidateIdealProfile(got); err != nil {
		t.Fatal(err)
	}
	if got, _ := UpgradeLegacyIdealProfile(domain.IdealProfile{}); len(got) != 0 {
		t.Fatalf("an empty profile stays empty (and fails validation): %v", got)
	}
}

func TestUpgradeLegacyIdealProfileMapsCallback(t *testing.T) {
	p := domain.IdealProfile{
		domain.DimLength: "Medium", domain.DimTopic: "Work", domain.DimComplexity: "Moderate",
		domain.DimWordplay: "Medium", domain.DimHumorStyle: "Callback",
	}
	got, upgraded := UpgradeLegacyIdealProfile(p)
	if !upgraded || got[domain.DimHumorStyle] != HumorStyleNone {
		t.Fatalf("got %v (upgraded %v); want Callback mapped to %q", got, upgraded, HumorStyleNone)
	}
}
