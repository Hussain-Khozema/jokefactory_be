package scoring

import (
	"slices"
	"strings"

	"jokefactory/src/core/domain"
)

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
	domain.DimHumorStyle,
	domain.DimComplexity,
	domain.DimWordplay,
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
	domain.DimHumorStyle: {
		Dimension: domain.DimHumorStyle,
		Scoring:   Categorical,
		Categories: []string{
			"Pun", "Observational", "Irony", "Absurdity", "Exaggeration",
			"Self-deprecating", "Anti-joke", HumorStyleNone,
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
	domain.DimTitleFit: {
		Dimension:  domain.DimTitleFit,
		Scoring:    Graded,
		Categories: []string{"Perfect", "Strong", "Moderate", "Weak", "Mismatch"},
		HasIdeal:   false,
	},
}

// HumorStyleNone is the Humor Style catch-all, for a joke that fits none of
// the named styles.
const HumorStyleNone = "None of the above"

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

// MaxTopics is how many topics the classifier may give one joke. A joke that
// is about two things matches a customer who wants either; the cap keeps a
// joke from claiming every topic.
const MaxTopics = 2

// TopicSeparator joins a joke's topics into its one stored Topic category,
// most fitting first: "Animals|Work".
const TopicSeparator = "|"

// SplitTopics returns the topics in a joke's stored Topic category.
func SplitTopics(category string) []string {
	if category == "" {
		return nil
	}
	return strings.Split(category, TopicSeparator)
}

// JoinTopics stores topics as one Topic category: duplicates and blanks are
// dropped and at most MaxTopics are kept, in the order given.
func JoinTopics(topics []string) string {
	kept := make([]string, 0, MaxTopics)
	for _, t := range topics {
		t = strings.TrimSpace(t)
		if t == "" || slices.Contains(kept, t) {
			continue
		}
		kept = append(kept, t)
		if len(kept) == MaxTopics {
			break
		}
	}
	return strings.Join(kept, TopicSeparator)
}

// IsValidClassification reports whether category is a valid classification of
// a joke on dim: one allowed category, or for Topic one to MaxTopics distinct
// allowed topics joined by TopicSeparator.
func IsValidClassification(dim domain.Dimension, category string) bool {
	if dim != domain.DimTopic {
		return IsValidCategory(dim, category)
	}
	topics := SplitTopics(category)
	if len(topics) == 0 || len(topics) > MaxTopics || JoinTopics(topics) != category {
		return false
	}
	for _, t := range topics {
		if !IsValidCategory(dim, t) {
			return false
		}
	}
	return true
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
