package scoring

import (
	"slices"

	"jokefactory/src/core/domain"
)

// Classification maps each of the six dimensions to the joke's category. Its
// Topic holds one or two topics (see JoinTopics).
type Classification map[domain.Dimension]string

// IdealProfile maps the five selectable dimensions to the instructor's ideal
// category; its Topic holds the three topics customers want, most wanted first
// (customer_topic.go). Title Fit must not appear — it is scored intrinsically.
type IdealProfile map[domain.Dimension]string

// DimFit returns the per-dimension fit in [0, 1] using the 3-tier model:
//
//   - Ordinal:     1.0 exact, 0.5 adjacent (±1 in ordered list), else 0.
//   - Categorical: 1.0 when the joke's category is the ideal's, else 0. For
//     Topic, any of the joke's one or two topics may match any of the ideal's
//     three: some customers want it (FitFor gives one customer's fit).
//   - Graded (Title Fit): Perfect=1, Strong=0.75, Moderate=0.5, Weak=0.25, Mismatch=0.
//
// Unknown / invalid categories yield 0.
func DimFit(dim domain.Dimension, ideal, joke string) float64 {
	spec, ok := Specs[dim]
	if !ok {
		return 0
	}

	switch spec.Scoring {
	case Graded:
		return gradedFit(joke)
	case Categorical:
		return categoricalFit(ideal, joke)
	case Ordinal:
		return ordinalFit(dim, ideal, joke)
	default:
		return 0
	}
}

// TrueFit sums dim_fit across all six dimensions: the fit for the customers who
// want the joke's topic. Range is [0, 6] when every
// dimension has a valid classification entry.
func TrueFit(classification Classification, profile IdealProfile) float64 {
	var sum float64
	for _, dim := range AllDimensions {
		jokeCat := classification[dim]
		idealCat := profile[dim] // empty for Title Fit; ignored by DimFit graded path
		sum += DimFit(dim, idealCat, jokeCat)
	}
	return sum
}

func gradedFit(joke string) float64 {
	if score, ok := titleFitGrades[joke]; ok {
		return score
	}
	return 0
}

func categoricalFit(ideal, joke string) float64 {
	if joke == "" || ideal == "" {
		return 0
	}
	wanted := SplitTopics(ideal)
	for _, c := range SplitTopics(joke) {
		if slices.Contains(wanted, c) {
			return 1
		}
	}
	return 0
}

func ordinalFit(dim domain.Dimension, ideal, joke string) float64 {
	if joke == "" || ideal == "" {
		return 0
	}

	ji := CategoryIndex(dim, joke)
	ii := CategoryIndex(dim, ideal)
	if ji < 0 || ii < 0 {
		return 0
	}
	diff := ji - ii
	if diff < 0 {
		diff = -diff
	}
	switch diff {
	case 0:
		return 1.0
	case 1:
		return 0.5
	default:
		return 0
	}
}
