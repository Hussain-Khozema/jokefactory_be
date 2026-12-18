package domain

const (
	DefaultCustomerBudget        = 5.0
	DefaultInstructorBatchSize   = 5
	DefaultMarketPrice           = 1.0
	DefaultCostOfPublishing      = 0.25
	DefaultCostOfDiscard         = 0.0
	DefaultCustomerCount         = 150
	DefaultBuyThreshold          = 3.5 // of a possible 6
	DefaultJitter                = 0.5 // each customer needs 3 to 4
	DefaultSwapMargin            = 0.5
	DefaultFeedbackJokeCount     = 3
	DefaultFeedbackPassThreshold = 0.75

	// DefaultRound2BatchSize is Round 2's batch_size: a cap there (1 to 10
	// jokes), where Round 1's DefaultInstructorBatchSize is exact.
	DefaultRound2BatchSize = 10

	// Lean is the only mode this branch plays: one rule set for both rounds.
	DefaultMarketMode                = MarketLean
	DefaultArrivalWindowSeconds      = 900
	DefaultSetupCostPerBatch         = 0.0
	DefaultCarryingCostPerJokeMinute = 0.0
	DefaultWIPLimit                  = 0
	DefaultPreferenceBase            = 5.0

	// One cost by default: $0.25 per released joke (DefaultCostOfPublishing),
	// paid by Marketing. Hosting, shipping, storage and discard default to 0;
	// the columns and the API keep them as knobs.
	DefaultShippingFeeSmall        = 0.0
	DefaultShippingFeeStandard     = 0.0
	DefaultShippingFeeLarge        = 0.0
	DefaultStorageFeePerJokeMinute = 0.0
	DefaultHostingFeePerJokeMinute = 0.0

	// DefaultCustomersPerTeam sizes a window-mode LEAN round's market to the
	// class: at StartRound customer_count becomes this × the teams staffed at
	// that moment. 0 keeps the fixed DefaultCustomerCount. Steady arrivals
	// (DefaultCustomersPerMinutePerTeam > 0) replace the window by default,
	// so this is 0.
	DefaultCustomersPerTeam = 0

	// DefaultCustomersPerMinutePerTeam: customers arrive at this rate for
	// every team staffed at start, for as long as the round runs, each
	// shopping once and leaving. 0 falls back to the arrival window.
	DefaultCustomersPerMinutePerTeam = 2.0

	// DefaultStartingBalance is the cash every team starts a round with; a
	// team's balance is this plus its profit.
	DefaultStartingBalance = 20.0

	// DefaultMaxSalesPerJoke is how many times one joke can sell before it is
	// sold out, so a team cannot live on a single hit. 0 means no limit.
	DefaultMaxSalesPerJoke = 20
)
