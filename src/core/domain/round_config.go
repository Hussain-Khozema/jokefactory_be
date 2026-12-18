package domain

// RoundConfig holds instructor-tunable parameters for a round.
type RoundConfig struct {
	CustomerBudget        float64
	BatchSize             int
	MarketPrice           float64
	CostOfPublishing      float64
	CostOfDiscard         float64
	CustomerCount         int
	BuyThreshold          float64
	Jitter                float64
	SwapMargin            float64
	FeedbackJokeCount     int
	FeedbackPassThreshold float64

	// Lean market mode (see market_mode.go). Ignored when MarketMode is CLASSIC.
	MarketMode                MarketMode
	ArrivalWindowSeconds      int
	SetupCostPerBatch         float64
	CarryingCostPerJokeMinute float64
	WIPLimit                  int
	PreferenceBase            float64

	// Lean fees (see lean_fees.go). They replace SetupCostPerBatch and
	// CarryingCostPerJokeMinute, which are still stored but no longer read.
	ShippingFeeSmall        float64
	ShippingFeeStandard     float64
	ShippingFeeLarge        float64
	StorageFeePerJokeMinute float64
	HostingFeePerJokeMinute float64

	// CustomersPerTeam > 0 makes a LEAN round's customer_count, at start,
	// CustomersPerTeam × the teams staffed then; 0 keeps CustomerCount.
	// Ignored when CustomersPerMinutePerTeam > 0.
	CustomersPerTeam int

	// CustomersPerMinutePerTeam > 0 switches a LEAN round to steady
	// arrivals: this many customers per staffed team arrive every minute
	// until the round ends (see AICustomerService.ServeArrivals).
	CustomersPerMinutePerTeam float64
	// MarketTeams is the staffed-team count steady arrivals are sized for.
	// StartRound sets it; it is not an instructor setting.
	MarketTeams int

	// StartingBalance is each team's cash at the start of the round.
	StartingBalance float64

	// MaxSalesPerJoke is how many times a LEAN round sells one joke before it
	// is sold out; a team's copies of the same text share it. 0 means no limit.
	MaxSalesPerJoke int
}

// IdealProfile maps each selectable dimension to its ideal category.
// Excludes Title Fit (intrinsic / graded).
type IdealProfile map[Dimension]string

// DefaultRoundConfig returns the Lean defaults (one rule set for both rounds,
// docs/superpowers/specs/2026-10-11-lean-fees-next-step-design.md §4) with
// Round 1's batch size; DefaultRoundConfigFor gives a later round its own.
func DefaultRoundConfig() RoundConfig {
	return RoundConfig{
		CustomerBudget:        DefaultCustomerBudget,
		BatchSize:             DefaultInstructorBatchSize,
		MarketPrice:           DefaultMarketPrice,
		CostOfPublishing:      DefaultCostOfPublishing,
		CostOfDiscard:         DefaultCostOfDiscard,
		CustomerCount:         DefaultCustomerCount,
		BuyThreshold:          DefaultBuyThreshold,
		Jitter:                DefaultJitter,
		SwapMargin:            DefaultSwapMargin,
		FeedbackJokeCount:     DefaultFeedbackJokeCount,
		FeedbackPassThreshold: DefaultFeedbackPassThreshold,

		MarketMode:                DefaultMarketMode,
		ArrivalWindowSeconds:      DefaultArrivalWindowSeconds,
		SetupCostPerBatch:         DefaultSetupCostPerBatch,
		CarryingCostPerJokeMinute: DefaultCarryingCostPerJokeMinute,
		WIPLimit:                  DefaultWIPLimit,
		PreferenceBase:            DefaultPreferenceBase,

		ShippingFeeSmall:        DefaultShippingFeeSmall,
		ShippingFeeStandard:     DefaultShippingFeeStandard,
		ShippingFeeLarge:        DefaultShippingFeeLarge,
		StorageFeePerJokeMinute: DefaultStorageFeePerJokeMinute,
		HostingFeePerJokeMinute: DefaultHostingFeePerJokeMinute,

		CustomersPerTeam:          DefaultCustomersPerTeam,
		CustomersPerMinutePerTeam: DefaultCustomersPerMinutePerTeam,
		StartingBalance:           DefaultStartingBalance,
		MaxSalesPerJoke:           DefaultMaxSalesPerJoke,
	}
}

// ConfigFromRound copies persisted knobs off a Round.
func ConfigFromRound(r *Round) RoundConfig {
	if r == nil {
		return DefaultRoundConfig()
	}
	return RoundConfig{
		CustomerBudget:        r.CustomerBudget,
		BatchSize:             r.BatchSize,
		MarketPrice:           r.MarketPrice,
		CostOfPublishing:      r.CostOfPublishing,
		CostOfDiscard:         r.CostOfDiscard,
		CustomerCount:         r.CustomerCount,
		BuyThreshold:          r.BuyThreshold,
		Jitter:                r.Jitter,
		SwapMargin:            r.SwapMargin,
		FeedbackJokeCount:     r.FeedbackJokeCount,
		FeedbackPassThreshold: r.FeedbackPassThreshold,

		MarketMode:                r.MarketMode,
		ArrivalWindowSeconds:      r.ArrivalWindowSeconds,
		SetupCostPerBatch:         r.SetupCostPerBatch,
		CarryingCostPerJokeMinute: r.CarryingCostPerJokeMinute,
		WIPLimit:                  r.WIPLimit,
		PreferenceBase:            r.PreferenceBase,

		ShippingFeeSmall:        r.ShippingFeeSmall,
		ShippingFeeStandard:     r.ShippingFeeStandard,
		ShippingFeeLarge:        r.ShippingFeeLarge,
		StorageFeePerJokeMinute: r.StorageFeePerJokeMinute,
		HostingFeePerJokeMinute: r.HostingFeePerJokeMinute,

		CustomersPerTeam:          r.CustomersPerTeam,
		CustomersPerMinutePerTeam: r.CustomersPerMinutePerTeam,
		MarketTeams:               r.MarketTeams,
		StartingBalance:           r.StartingBalance,
		MaxSalesPerJoke:           r.MaxSalesPerJoke,
	}
}
