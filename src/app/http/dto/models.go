package dto

import "jokefactory/src/core/domain"

// SessionJoinRequest is the payload for /v1/session/join.
type SessionJoinRequest struct {
	DisplayName string `json:"display_name" binding:"required"`
}

// WalkthroughRequest is the payload for /v1/session/walkthrough.
type WalkthroughRequest struct {
	Status string `json:"status" binding:"required"`
}

// BatchSubmitRequest is the payload for submitting a batch. Exactly one of
// Jokes and RawText carries the submission: a JM either sends a split array of
// jokes or an unsplit raw blob for Marketing to split. Neither field is
// binding:"required", because "exactly one of" cannot be expressed as a
// binding tag; the rule is enforced in BatchService.Submit.
type BatchSubmitRequest struct {
	TeamID  int64    `json:"team_id" binding:"required"`
	Jokes   []string `json:"jokes"`
	RawText string   `json:"raw_text"`
}

// AssignRequest is used for instructor assign endpoint.
type AssignRequest struct {
	TeamCount int `json:"team_count" binding:"required"`
}

// PatchUserRequest is used for instructor patch user endpoint.
type PatchUserRequest struct {
	Status string  `json:"status" binding:"required"`
	Role   *string `json:"role"`
	TeamID *int64  `json:"team_id"`
}

// PublishJokeDecision is one joke's Marketing publish/discard choice.
type PublishJokeDecision struct {
	JokeID      int64  `json:"joke_id" binding:"required"`
	JokeTitle   string `json:"joke_title"`
	IsPublished bool   `json:"is_published"`
}

// BatchSplitRequest is the payload for POST /marketing/batches/{id}/split.
// Marketing cuts the Joke Maker's unsplit raw blob into individual jokes; this
// is where joke ids are first assigned.
type BatchSplitRequest struct {
	Jokes []string `json:"jokes" binding:"required"`
}

// PublishRequest is the payload for POST /marketing/batches/{id}/publish.
// Note is Marketing's optional note to the Joke Maker; absent, null or blank
// stores NULL (see usecase.NormalizeMarketingNote).
type PublishRequest struct {
	Jokes []PublishJokeDecision `json:"jokes" binding:"required"`
	Note  *string               `json:"note"`
}

// FeedbackJoke is one curated joke entry on GET .../feedback.
type FeedbackJoke struct {
	JokeID            int64    `json:"joke_id"`
	JokeTitle         string   `json:"joke_title"`
	WasBought         bool     `json:"was_bought"`
	GoodDimensions    []string `json:"good_dimensions"`
	ImproveDimensions []string `json:"improve_dimensions"`
	// ImproveHints maps a missed ordinal dimension to LOWER or HIGHER: which
	// way to move along its scale, never how far.
	ImproveHints map[string]string `json:"improve_hints"`
	// JokeCount is how many separate jokes the classifier found in the text.
	// Above 1, Marketing released several jokes as one and no customer buys it.
	JokeCount int `json:"joke_count"`
	// SoldCount is how many customers bought the joke.
	SoldCount int `json:"sold_count"`
	// SoldOut is true once the joke, with the team's copies of it, has sold
	// max_sales_per_joke times.
	SoldOut bool `json:"sold_out"`
	// Dimensions is, for every released joke, each dimension's level (category)
	// and whether it landed, sold or not; [] until the joke is classified.
	Dimensions []FeedbackDimension `json:"dimensions"`
}

// FeedbackDimension is one dimension of a sold joke on GET .../feedback.
type FeedbackDimension struct {
	Dimension string `json:"dimension"`
	// Category is the joke's level on it; Topic may hold two, joined by "|".
	Category string `json:"category"`
	Landed   bool   `json:"landed"`
}

// ConfigRequest updates round configuration (instructor).
// All fields are optional; omitted values keep the existing round / defaults.
type ConfigRequest struct {
	CustomerBudget        *float64          `json:"customer_budget"`
	BatchSize             *int              `json:"batch_size"`
	MarketPrice           *float64          `json:"market_price"`
	CostOfPublishing      *float64          `json:"cost_of_publishing"`
	CostOfDiscard         *float64          `json:"cost_of_discard"`
	CustomerCount         *int              `json:"customer_count"`
	BuyThreshold          *float64          `json:"buy_threshold"`
	Jitter                *float64          `json:"jitter"`
	SwapMargin            *float64          `json:"swap_margin"`
	FeedbackJokeCount     *int              `json:"feedback_joke_count"`
	FeedbackPassThreshold *float64          `json:"feedback_pass_threshold"`
	IdealProfile          map[string]string `json:"ideal_profile"`

	// Lean market mode settings (see domain.MarketMode).
	MarketMode                *string  `json:"market_mode"`
	ArrivalWindowSeconds      *int     `json:"arrival_window_seconds"`
	SetupCostPerBatch         *float64 `json:"setup_cost_per_batch"`
	CarryingCostPerJokeMinute *float64 `json:"carrying_cost_per_joke_minute"`
	WIPLimit                  *int     `json:"wip_limit"` // 0 means no limit
	PreferenceBase            *float64 `json:"preference_base"`

	// Lean fees (domain/lean_fees.go): shipping per sent batch by size, and
	// storage / hosting per joke-minute. Locked once the round has started.
	ShippingFeeSmall        *float64 `json:"shipping_fee_small"`
	ShippingFeeStandard     *float64 `json:"shipping_fee_standard"`
	ShippingFeeLarge        *float64 `json:"shipping_fee_large"`
	StorageFeePerJokeMinute *float64 `json:"storage_fee_per_joke_minute"`
	HostingFeePerJokeMinute *float64 `json:"hosting_fee_per_joke_minute"`

	// CustomersPerTeam (0-1000): at start a LEAN round gets this many
	// customers per staffed team; 0 keeps customer_count. Locked once started.
	CustomersPerTeam *int `json:"customers_per_team"`

	// CustomersPerMinutePerTeam (0-60): customers arriving per staffed team
	// every minute until the round ends; 0 uses arrival_window_seconds.
	// Locked once started.
	CustomersPerMinutePerTeam *float64 `json:"customers_per_minute_per_team"`

	// StartingBalance (>= 0): each team's cash at the start. Locked once started.
	StartingBalance *float64 `json:"starting_balance"`

	// MaxSalesPerJoke (0-100000): times one joke can sell before it is sold
	// out; 0 means no limit. Locked once started.
	MaxSalesPerJoke *int `json:"max_sales_per_joke"`
}

// IdealProfileToDomain converts a string-keyed map to domain.IdealProfile.
func IdealProfileToDomain(raw map[string]string) domain.IdealProfile {
	if raw == nil {
		return nil
	}
	out := make(domain.IdealProfile, len(raw))
	for k, v := range raw {
		out[domain.Dimension(k)] = v
	}
	return out
}

// IdealProfileFromDomain converts domain.IdealProfile to a JSON-friendly map.
func IdealProfileFromDomain(profile domain.IdealProfile) map[string]string {
	if profile == nil {
		return nil
	}
	out := make(map[string]string, len(profile))
	for k, v := range profile {
		out[string(k)] = v
	}
	return out
}
