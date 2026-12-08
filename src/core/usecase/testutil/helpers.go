// Package testutil provides an in-memory Store implementation for usecase tests.
package testutil

import (
	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
)

// FiveFees is cfg with every Lean fee charging: shipping $1 / $2 / $3 per
// batch of 1–4 / 5 / 6+ jokes, storage $0.05 and hosting $0.05 per
// joke-minute, listing $0.10 per released joke and discard $0.01 per joke.
// For tests whose arithmetic is about those fees; the defaults charge only
// listing.
func FiveFees(cfg domain.RoundConfig) domain.RoundConfig {
	cfg.ShippingFeeSmall, cfg.ShippingFeeStandard, cfg.ShippingFeeLarge = 1, 2, 3
	cfg.StorageFeePerJokeMinute = 0.05
	cfg.HostingFeePerJokeMinute = 0.05
	cfg.CostOfPublishing = 0.1
	cfg.CostOfDiscard = 0.01
	return cfg
}

func ValidIdealProfile() domain.IdealProfile {
	return domain.IdealProfile{
		domain.DimLength:     scoring.LengthMedium,
		domain.DimTopic:      "Work",
		domain.DimHumorStyle: "Observational",
		domain.DimComplexity: "Moderate",
		domain.DimWordplay:   "Medium",
	}
}

func IdealLLMCats(profile domain.IdealProfile) map[domain.Dimension]string {
	return map[domain.Dimension]string{
		domain.DimTopic:      profile[domain.DimTopic],
		domain.DimHumorStyle: profile[domain.DimHumorStyle],
		domain.DimComplexity: profile[domain.DimComplexity],
		domain.DimWordplay:   profile[domain.DimWordplay],
		domain.DimTitleFit:   "Perfect",
	}
}

func PurchaseCount(store *Store, jokeID int64) int {
	n := 0
	for _, p := range store.Purchases {
		if p.JokeID == jokeID {
			n++
		}
	}
	return n
}
