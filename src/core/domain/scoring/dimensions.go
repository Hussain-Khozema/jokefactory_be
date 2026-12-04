package scoring

import "jokefactory/src/core/domain"

// Type describes how a dimension contributes to dim_fit.
type Type string

const (
	// Ordinal scores 1.0 exact, 0.5 adjacent, else 0.
	Ordinal Type = "ordinal"
	// Categorical scores 1.0 on exact match, else 0.
	Categorical Type = "categorical"
	// Graded maps Title Fit categories to an intrinsic [0,1] score.
	Graded Type = "graded"
)

// DimensionSpec holds the static configuration for one judging dimension.
type DimensionSpec struct {
	Dimension  domain.Dimension
	Scoring    Type
	Categories []string
	// HasIdeal is false only for Title Fit (intrinsic / graded).
	HasIdeal bool
}

// AllDimensions is the fixed order used when summing true_fit (0–6).
var AllDimensions = []domain.Dimension{
	domain.DimLength,
	domain.DimTopic,
	domain.DimComplexity,
	domain.DimWordplay,
	domain.DimTimeliness,
	domain.DimTitleFit,
}

// Specs is the single source of truth for category lists and scoring types.
// Ordinal category lists are ordered: adjacency is defined by position.
var Specs = map[domain.Dimension]DimensionSpec{
	domain.DimLength: {
		Dimension:  domain.DimLength,
		Scoring:    Ordinal,
		Categories: []string{LengthShort, LengthMedium, LengthLong},
		HasIdeal:   true,
	},
	domain.DimTopic: {
		Dimension: domain.DimTopic,
		Scoring:   Categorical,
		Categories: []string{
			"Work", "Relationships", "Family", "Food", "Technology",
			"Animals", "School", "Money", "Travel", "Health",
			"Sports", "Politics", "Everyday", "Language", "Other",
		},
		HasIdeal: true,
	},
	domain.DimComplexity: {
		Dimension:  domain.DimComplexity,
		Scoring:    Ordinal,
		Categories: []string{"Simple", "Moderate", "Thoughtful", "Expert"},
		HasIdeal:   true,
	},
	domain.DimWordplay: {
		Dimension:  domain.DimWordplay,
		Scoring:    Ordinal,
		Categories: []string{"None", "Medium", "Heavy"},
		HasIdeal:   true,
	},
	domain.DimTimeliness: {
		Dimension:  domain.DimTimeliness,
		Scoring:    Ordinal,
		Categories: []string{"Current events", "Moderate", "Timeless"},
		HasIdeal:   true,
	},
	domain.DimTitleFit: {
		Dimension:  domain.DimTitleFit,
		Scoring:    Graded,
		Categories: []string{"Perfect", "Strong", "Moderate", "Weak", "Mismatch"},
		HasIdeal:   false,
	},
}

// IdealDimensions are the dimensions that have an instructor ideal selector
// (excludes Title Fit).
func IdealDimensions() []domain.Dimension {
	out := make([]domain.Dimension, 0, len(AllDimensions)-1)
	for _, d := range AllDimensions {
		if Specs[d].HasIdeal {
			out = append(out, d)
		}
	}
	return out
}

// LLMDimensions are the dimensions classified by the LLM (every one but Length).
func LLMDimensions() []domain.Dimension {
	out := make([]domain.Dimension, 0, len(AllDimensions)-1)
	for _, d := range AllDimensions {
		if d != domain.DimLength {
			out = append(out, d)
		}
	}
	return out
}

// IsValidCategory reports whether category is in the allowed list for dim.
func IsValidCategory(dim domain.Dimension, category string) bool {
	spec, ok := Specs[dim]
	if !ok {
		return false
	}
	for _, c := range spec.Categories {
		if c == category {
			return true
		}
	}
	return false
}

// ValidateIdealProfile checks that profile covers every ideal dimension with a
// category allowed by Specs, and names no other dimension.
func ValidateIdealProfile(profile domain.IdealProfile) error {
	if len(profile) == 0 {
		return domain.NewValidationError("ideal_profile", "ideal_profile is required")
	}
	for _, dim := range IdealDimensions() {
		cat, ok := profile[dim]
		if !ok || cat == "" {
			return domain.NewValidationError("ideal_profile", "missing category for "+string(dim))
		}
		if !IsValidCategory(dim, cat) {
			return domain.NewValidationError("ideal_profile", "invalid category for "+string(dim))
		}
	}
	for dim := range profile {
		spec, ok := Specs[dim]
		if !ok || !spec.HasIdeal {
			return domain.NewValidationError("ideal_profile", "dimension has no ideal selector: "+string(dim))
		}
	}
	return nil
}

// CategoryIndex returns the ordinal position of category in dim's list, or -1.
func CategoryIndex(dim domain.Dimension, category string) int {
	spec, ok := Specs[dim]
	if !ok {
		return -1
	}
	for i, c := range spec.Categories {
		if c == category {
			return i
		}
	}
	return -1
}

// titleFitGrades maps Title Fit categories to their intrinsic dim_fit.
var titleFitGrades = map[string]float64{
	"Perfect":  1.0,
	"Strong":   0.75,
	"Moderate": 0.5,
	"Weak":     0.25,
	"Mismatch": 0.0,
}

// MaxFit is the highest TrueFit a joke can score: 1 per dimension.
func MaxFit() float64 { return float64(len(AllDimensions)) }
