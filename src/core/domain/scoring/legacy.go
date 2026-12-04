package scoring

import "jokefactory/src/core/domain"

// legacyDimensions are the twelve-dimension rubric's dimensions that the
// six-dimension rubric dropped. A client built before the change may still
// send them in an ideal profile.
var legacyDimensions = map[domain.Dimension]bool{
	"HUMOR_STYLE": true, "EDGINESS": true, "STRUCTURE": true,
	"SETUP_PAYOFF": true, "CLARITY": true, "ENERGY": true,
}

// The new categories that old ones map onto.
const (
	moderate          = "Moderate"
	wordplayMedium    = "Medium"
	timelinessCurrent = "Current events"
)

// legacyCategories maps a kept dimension's old categories onto its new scale
// (the same mapping migration 0007 applied to stored profiles).
var legacyCategories = map[domain.Dimension]map[string]string{
	domain.DimComplexity: {"Very simple": "Simple"},
	domain.DimWordplay:   {"Light": wordplayMedium, moderate: wordplayMedium},
	domain.DimTimeliness: {
		"Slightly current": moderate, "Current": timelinessCurrent,
		"Very topical": timelinessCurrent, "Time-sensitive": timelinessCurrent,
	},
}

// UpgradeLegacyIdealProfile converts an ideal profile written for the
// twelve-dimension rubric to the six-dimension one: dropped dimensions are
// removed, FRESHNESS becomes TIMELINESS, and old categories map to the
// nearest new one. A current profile is returned unchanged. upgraded reports
// whether anything was converted, so callers can log old clients.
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
		if dim == "FRESHNESS" {
			dim, upgraded = domain.DimTimeliness, true
		}
		if mapped, ok := legacyCategories[dim][cat]; ok {
			cat, upgraded = mapped, true
		}
		out[dim] = cat
	}
	return out, upgraded
}
