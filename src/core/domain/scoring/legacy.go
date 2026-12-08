package scoring

import "jokefactory/src/core/domain"

// legacyDimensions are dimensions of earlier rubrics that the six-dimension
// rubric dropped: five from the twelve-dimension rubric, then Freshness and
// its successor Timeliness. A client built before a change may still send
// them in an ideal profile.
var legacyDimensions = map[domain.Dimension]bool{
	"EDGINESS": true, "STRUCTURE": true,
	"SETUP_PAYOFF": true, "CLARITY": true, "ENERGY": true,
	"FRESHNESS": true, "TIMELINESS": true,
}

// Categories named in the mapping below.
const (
	moderate       = "Moderate"
	wordplayMedium = "Medium"
)

// legacyCategories maps a kept dimension's old categories onto its new scale
// (the same mapping migration 0007 applied to stored profiles).
var legacyCategories = map[domain.Dimension]map[string]string{
	domain.DimComplexity: {"Very simple": "Simple"},
	domain.DimWordplay:   {"Light": wordplayMedium, moderate: wordplayMedium},
	// Callback was dropped: each joke is judged alone, so there is nothing
	// earlier for it to call back to.
	domain.DimHumorStyle: {"Callback": HumorStyleNone},
}

// DefaultHumorStyle fills in Humor Style for a profile from the five-dimension
// rubric, which had none (the frontend's default ideal).
const DefaultHumorStyle = "Observational"

// UpgradeLegacyIdealProfile converts an ideal profile written for an earlier
// rubric to the six-dimension one: dropped dimensions are removed, old
// categories map to the nearest new one, and a profile with no Humor Style
// gets DefaultHumorStyle, so a frontend built before Humor Style came back
// can still start a round. A current profile is returned
// unchanged. upgraded reports whether anything was converted, so callers can
// log old clients.
func UpgradeLegacyIdealProfile(p domain.IdealProfile) (out domain.IdealProfile, upgraded bool) {
	if p == nil {
		return nil, false
	}
	out = make(domain.IdealProfile, len(p))
	for dim, cat := range p {
		if legacyDimensions[dim] {
			upgraded = true
			continue
		}
		if mapped, ok := legacyCategories[dim][cat]; ok {
			cat, upgraded = mapped, true
		}
		out[dim] = cat
	}
	if _, ok := out[domain.DimHumorStyle]; !ok && len(out) > 0 {
		out[domain.DimHumorStyle], upgraded = DefaultHumorStyle, true
	}
	return out, upgraded
}
