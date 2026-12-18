package domain

import "time"

type Team struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type User struct {
	ID          int64
	DisplayName string
	Role        *Role
	TeamID      *int64
	Status      ParticipantStatus
	AssignedAt  *time.Time
	JoinedAt    time.Time
	CreatedAt   time.Time
	// Walkthrough is the pair's guided tour for its current role.
	Walkthrough WalkthroughStatus
}

type Round struct {
	ID                    int64
	RoundNumber           int
	Status                RoundStatus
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

	// Lean market mode (see market_mode.go).
	MarketMode                MarketMode
	ArrivalWindowSeconds      int
	SetupCostPerBatch         float64
	CarryingCostPerJokeMinute float64
	WIPLimit                  int
	PreferenceBase            float64

	// Lean fees (see lean_fees.go).
	ShippingFeeSmall        float64
	ShippingFeeStandard     float64
	ShippingFeeLarge        float64
	StorageFeePerJokeMinute float64
	HostingFeePerJokeMinute float64

	// CustomersPerTeam > 0: at StartRound a LEAN round's CustomerCount becomes
	// CustomersPerTeam × the staffed teams. 0 keeps CustomerCount as set.
	CustomersPerTeam int

	// Steady arrivals (see RoundConfig): the per-team rate, and the team
	// count it was sized for at start.
	CustomersPerMinutePerTeam float64
	MarketTeams               int

	// StartingBalance is each team's cash at the start of the round.
	StartingBalance float64

	// MaxSalesPerJoke is how many times a LEAN round sells one joke before it
	// is sold out; a team's copies of the same text share it. 0 means no limit.
	MaxSalesPerJoke int

	StartedAt      *time.Time
	EndedAt        *time.Time
	CreatedAt      time.Time
	IsPoppedActive bool

	// IsPractice marks the practice round (see practice.go): it plays by
	// Round 1's rules and is never listed with the game's rounds.
	IsPractice bool
}

type TeamRoundState struct {
	RoundID          int64
	TeamID           int64
	PointsEarned     int
	BatchesCreated   int
	BatchesProcessed int
	PublishedJokes   int
	DiscardedJokes   int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type Batch struct {
	ID          int64
	RoundID     int64
	TeamID      int64
	Status      BatchStatus
	SubmittedAt *time.Time
	ProcessedAt *time.Time
	LockedAt    *time.Time
	LockedBy    *int64
	CreatedAt   time.Time
	Jokes       []Joke
	// RawText is the JM's unsplit blob; nil once Marketing has split the batch.
	RawText *string
	// RawTextOriginal is the immutable copy set at submit, so unsplit is lossless.
	RawTextOriginal *string
	// MarketingNote is Marketing's note to the Joke Maker, written once when the
	// batch is published (released or discarded as a whole). Nil when Marketing
	// wrote nothing, and on batches published before migration 0004.
	MarketingNote *string
}

type Joke struct {
	ID            int64
	BatchID       int64
	Text          string
	Title         *string
	PublishStatus PublishStatus
	PublishedAt   *time.Time
	CreatedAt     time.Time
	// SoldCount is how many AI customers currently hold this joke, counted from
	// purchases - the same source the market board counts, so the two agree.
	SoldCount int
	// FirstSoldAt is the earliest purchase event for this joke. It outlives the
	// holdings: a joke every buyer returned has SoldCount 0 but keeps its
	// timestamp, which is what the sales lead-time reads.
	FirstSoldAt *time.Time
	// SoldOut is true once the joke, with its team's copies of it, has sold the
	// round's MaxSalesPerJoke times: no customer can buy it any more.
	SoldOut bool
}

// AICustomer is a simulated buyer for a round.
type AICustomer struct {
	ID                int64
	RoundID           int64
	PersonalThreshold float64
	StartingBudget    float64
	RemainingBudget   float64
	CreatedAt         time.Time
	// Lean mode only. ArrivesAt is when this customer shops; ShoppedAt is set
	// once they have, so they are never served twice. Both nil in CLASSIC.
	ArrivesAt *time.Time
	ShoppedAt *time.Time
	// ArrivalSeq numbers steady arrivals (1, 2, …) so each is created once;
	// nil for customers generated at start.
	ArrivalSeq *int
	// Topic is the topic this customer wants, one of the round's three; "" when
	// every customer wants the same (scoring.CustomerTopic).
	Topic string
}

// Purchase is one AI customer's holding of a published joke.
type Purchase struct {
	ID           int64
	RoundID      int64
	AICustomerID int64
	JokeID       int64
	TeamID       int64
	Price        float64
	CreatedAt    time.Time
}
