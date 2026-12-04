package scoring

import (
	"math"
	"testing"

	"jokefactory/src/core/domain"
)

func TestDimFitOrdinal(t *testing.T) {
	t.Parallel()
	dim := domain.DimComplexity // Simple, Moderate, Thoughtful, Expert

	cases := []struct {
		name        string
		ideal, joke string
		want        float64
	}{
		{"exact", "Moderate", "Moderate", 1.0},
		{"adjacent_up", "Moderate", "Thoughtful", 0.5},
		{"adjacent_down", "Moderate", "Simple", 0.5},
		{"two_steps", "Moderate", "Expert", 0.0},
		{"far", "Simple", "Expert", 0.0},
		{"dropped_category", "Simple", "Very simple", 0.0},
		{"invalid_joke", "Moderate", "Nope", 0.0},
		{"empty", "Moderate", "", 0.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := DimFit(dim, tc.ideal, tc.joke)
			if got != tc.want {
				t.Fatalf("DimFit(%s, %q, %q) = %v, want %v", dim, tc.ideal, tc.joke, got, tc.want)
			}
		})
	}
}

func TestDimFitTimeliness(t *testing.T) {
	t.Parallel()
	dim := domain.DimTimeliness // Current events, Moderate, Timeless

	cases := []struct {
		name        string
		ideal, joke string
		want        float64
	}{
		{"exact", "Timeless", "Timeless", 1.0},
		{"adjacent", "Timeless", "Moderate", 0.5},
		{"opposite_ends", "Timeless", "Current events", 0.0},
		{"middle_is_adjacent_to_both", "Moderate", "Current events", 0.5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := DimFit(dim, tc.ideal, tc.joke); got != tc.want {
				t.Fatalf("DimFit(%s, %q, %q) = %v, want %v", dim, tc.ideal, tc.joke, got, tc.want)
			}
		})
	}
}

func TestDimFitCategorical(t *testing.T) {
	t.Parallel()
	dim := domain.DimTopic

	if got := DimFit(dim, "Work", "Work"); got != 1.0 {
		t.Fatalf("exact match = %v, want 1.0", got)
	}
	if got := DimFit(dim, "Work", "Food"); got != 0.0 {
		t.Fatalf("mismatch = %v, want 0.0", got)
	}
}

func TestDimFitTitleFitGraded(t *testing.T) {
	t.Parallel()
	dim := domain.DimTitleFit
	grades := map[string]float64{
		"Perfect": 1.0, "Strong": 0.75, "Moderate": 0.5, "Weak": 0.25, "Mismatch": 0.0,
	}
	for cat, want := range grades {
		// Ideal is ignored for graded / intrinsic scoring.
		got := DimFit(dim, "", cat)
		if got != want {
			t.Fatalf("TitleFit %q = %v, want %v", cat, got, want)
		}
	}
	if got := DimFit(dim, "ignored", "bogus"); got != 0 {
		t.Fatalf("invalid TitleFit = %v, want 0", got)
	}
}

func TestWorkedExample_TrueFit425(t *testing.T) {
	t.Parallel()
	profile := IdealProfile{
		domain.DimLength:     "Medium",
		domain.DimTopic:      "Work",
		domain.DimComplexity: "Moderate",
		domain.DimWordplay:   "Medium",
		domain.DimTimeliness: "Timeless",
	}
	classification := Classification{
		domain.DimLength:     "Medium",     // 1.0 exact
		domain.DimTopic:      "Work",       // 1.0 match
		domain.DimComplexity: "Thoughtful", // 0.5 adjacent
		domain.DimWordplay:   "Heavy",      // 0.5 adjacent
		domain.DimTimeliness: "Moderate",   // 0.5 adjacent
		domain.DimTitleFit:   "Strong",     // 0.75 graded
	}

	wantDims := map[domain.Dimension]float64{
		domain.DimLength: 1.0, domain.DimTopic: 1.0, domain.DimComplexity: 0.5,
		domain.DimWordplay: 0.5, domain.DimTimeliness: 0.5, domain.DimTitleFit: 0.75,
	}
	for dim, want := range wantDims {
		got := DimFit(dim, profile[dim], classification[dim])
		if got != want {
			t.Errorf("dim_fit[%s] = %v, want %v", dim, got, want)
		}
	}

	got := TrueFit(classification, profile)
	const want = 4.25
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("TrueFit = %v, want %v", got, want)
	}
}

func TestOppositeJoke_Zero(t *testing.T) {
	t.Parallel()
	// Ideal at one end of each ordered scale so the opposite end scores 0.
	profile := IdealProfile{
		domain.DimLength:     "Short",
		domain.DimTopic:      "Work",
		domain.DimComplexity: "Expert",
		domain.DimWordplay:   "None",
		domain.DimTimeliness: "Timeless",
	}
	classification := Classification{
		domain.DimLength:     "Long",           // Short↔Long → 0
		domain.DimTopic:      "Politics",       // categorical miss → 0
		domain.DimComplexity: "Simple",         // Expert↔Simple → 0
		domain.DimWordplay:   "Heavy",          // None↔Heavy → 0
		domain.DimTimeliness: "Current events", // Timeless↔Current events → 0
		domain.DimTitleFit:   "Mismatch",       // graded 0
	}

	if got := TrueFit(classification, profile); got != 0 {
		t.Fatalf("opposite TrueFit = %v, want 0", got)
	}
}

func TestPerfectMatch_TrueFit6(t *testing.T) {
	t.Parallel()
	profile := IdealProfile{
		domain.DimLength:     "Medium",
		domain.DimTopic:      "Work",
		domain.DimComplexity: "Moderate",
		domain.DimWordplay:   "Medium",
		domain.DimTimeliness: "Timeless",
	}
	classification := Classification{
		domain.DimLength:     "Medium",
		domain.DimTopic:      "Work",
		domain.DimComplexity: "Moderate",
		domain.DimWordplay:   "Medium",
		domain.DimTimeliness: "Timeless",
		domain.DimTitleFit:   "Perfect",
	}
	if got := TrueFit(classification, profile); got != 6.0 {
		t.Fatalf("perfect TrueFit = %v, want 6.0", got)
	}
}
