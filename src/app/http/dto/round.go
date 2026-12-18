package dto

import (
	"math"
	"time"

	"jokefactory/src/core/domain"
)

// PublicRound is the student-safe round projection.
// Hides buy_threshold, jitter, swap_margin, and ideal_profile.
type PublicRound struct {
	ID                int64   `json:"id"`
	RoundNumber       int     `json:"round_number"`
	Status            string  `json:"status"`
	BatchSize         int     `json:"batch_size"`
	MaxBatchSize      int     `json:"max_batch_size"`
	CustomerBudget    float64 `json:"customer_budget"`
	MarketPrice       float64 `json:"market_price"`
	CostOfPublishing  float64 `json:"cost_of_publishing"`
	CostOfDiscard     float64 `json:"cost_of_discard"`
	CustomerCount     int     `json:"customer_count"`
	FeedbackJokeCount int     `json:"feedback_joke_count"`
	StartedAt         any     `json:"started_at"`
	EndedAt           any     `json:"ended_at"`
	IsPoppedActive    bool    `json:"is_popped_active"`

	// Lean market mode. Students see these so the UI can show lean controls.
	MarketMode                string  `json:"market_mode"`
	ArrivalWindowSeconds      int     `json:"arrival_window_seconds"`
	SetupCostPerBatch         float64 `json:"setup_cost_per_batch"`
	CarryingCostPerJokeMinute float64 `json:"carrying_cost_per_joke_minute"`
	WIPLimit                  int     `json:"wip_limit"` // 0 means no limit

	// Lean fees. Students see them so their screens can quote the real amounts.
	ShippingFeeSmall        float64 `json:"shipping_fee_small"`
	ShippingFeeStandard     float64 `json:"shipping_fee_standard"`
	ShippingFeeLarge        float64 `json:"shipping_fee_large"`
	StorageFeePerJokeMinute float64 `json:"storage_fee_per_joke_minute"`
	HostingFeePerJokeMinute float64 `json:"hosting_fee_per_joke_minute"`

	// CustomersPerTeam (0 = fixed customer_count). Not secret; on the public
	// round so the instructor CONFIG screen can show the stored value.
	CustomersPerTeam int `json:"customers_per_team"`

	// Steady arrivals: customers per staffed team per minute (0 = arrival
	// window), and the staffed teams the round was sized for at start.
	CustomersPerMinutePerTeam float64 `json:"customers_per_minute_per_team"`
	MarketTeams               int     `json:"market_teams"`

	// StartingBalance is each team's cash at the start of the round.
	StartingBalance float64 `json:"starting_balance"`

	// MaxSalesPerJoke is how many times one joke can sell before it is sold
	// out (0 = no limit). Students see it, so a sold-out joke is no surprise.
	MaxSalesPerJoke int `json:"max_sales_per_joke"`
}

// InstructorRound includes engine knobs instructors may tune.
type InstructorRound struct {
	PublicRound
	BuyThreshold          float64           `json:"buy_threshold"`
	Jitter                float64           `json:"jitter"`
	SwapMargin            float64           `json:"swap_margin"`
	FeedbackPassThreshold float64           `json:"feedback_pass_threshold"`
	IdealProfile          map[string]string `json:"ideal_profile,omitempty"`
	// PreferenceBase is instructor-only, like buy_threshold.
	PreferenceBase float64 `json:"preference_base"`
}

// ToPublicRound maps a domain round for student endpoints.
func ToPublicRound(rd *domain.Round) PublicRound {
	maxBatch := rd.BatchSize
	if rd.RoundNumber >= 2 {
		maxBatch = rd.BatchSize
	}
	return PublicRound{
		ID:                rd.ID,
		RoundNumber:       rd.RoundNumber,
		Status:            string(rd.Status),
		BatchSize:         rd.BatchSize,
		MaxBatchSize:      maxBatch,
		CustomerBudget:    rd.CustomerBudget,
		MarketPrice:       rd.MarketPrice,
		CostOfPublishing:  rd.CostOfPublishing,
		CostOfDiscard:     rd.CostOfDiscard,
		CustomerCount:     rd.CustomerCount,
		FeedbackJokeCount: rd.FeedbackJokeCount,
		StartedAt:         rd.StartedAt,
		EndedAt:           rd.EndedAt,
		IsPoppedActive:    rd.IsPoppedActive,

		MarketMode:                string(rd.MarketMode),
		ArrivalWindowSeconds:      rd.ArrivalWindowSeconds,
		SetupCostPerBatch:         rd.SetupCostPerBatch,
		CarryingCostPerJokeMinute: rd.CarryingCostPerJokeMinute,
		WIPLimit:                  rd.WIPLimit,

		ShippingFeeSmall:        rd.ShippingFeeSmall,
		ShippingFeeStandard:     rd.ShippingFeeStandard,
		ShippingFeeLarge:        rd.ShippingFeeLarge,
		StorageFeePerJokeMinute: rd.StorageFeePerJokeMinute,
		HostingFeePerJokeMinute: rd.HostingFeePerJokeMinute,

		CustomersPerTeam: rd.CustomersPerTeam,

		CustomersPerMinutePerTeam: rd.CustomersPerMinutePerTeam,
		MarketTeams:               rd.MarketTeams,
		StartingBalance:           rd.StartingBalance,
		MaxSalesPerJoke:           rd.MaxSalesPerJoke,
	}
}

// PracticeRound is the practice round as every client sees it.
type PracticeRound struct {
	PublicRound
	// SecondsLeft counts down on the server's clock, so a student's laptop with
	// a wrong clock still shows the right time. 0 once practice is over.
	SecondsLeft int `json:"seconds_left"`
}

// ToPracticeRound maps the practice round with the time it has left at now.
func ToPracticeRound(rd *domain.Round, now time.Time) PracticeRound {
	out := PracticeRound{PublicRound: ToPublicRound(rd)}
	if rd.Status == domain.RoundActive && rd.StartedAt != nil {
		left := domain.PracticeDuration - now.Sub(*rd.StartedAt)
		out.SecondsLeft = max(int(math.Ceil(left.Seconds())), 0)
	}
	return out
}

// ToInstructorRound maps a domain round plus optional ideal profile.
func ToInstructorRound(rd *domain.Round, profile domain.IdealProfile) InstructorRound {
	return InstructorRound{
		PublicRound:           ToPublicRound(rd),
		BuyThreshold:          rd.BuyThreshold,
		Jitter:                rd.Jitter,
		SwapMargin:            rd.SwapMargin,
		FeedbackPassThreshold: rd.FeedbackPassThreshold,
		IdealProfile:          IdealProfileFromDomain(profile),
		PreferenceBase:        rd.PreferenceBase,
	}
}
