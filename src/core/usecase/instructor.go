package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
	"jokefactory/src/core/ports"
)

type InstructorService struct {
	repo          ports.Store
	aiCustomers   *AICustomerService
	stats         *StatsService
	idealExamples *IdealExampleService
	log           *slog.Logger
}

// SetIdealExamples turns on the example ideal joke written when a round starts (nil turns it off).
func (s *InstructorService) SetIdealExamples(svc *IdealExampleService) { s.idealExamples = svc }

// IdealExample returns the round's example ideal joke, starting it if the round
// has started and none is held (after a restart, or a round started before the
// feature existed). Nil when the feature is off or the round has not started.
func (s *InstructorService) IdealExample(ctx context.Context, round *domain.Round) *IdealExample {
	if s.idealExamples == nil || round == nil || round.StartedAt == nil {
		return nil
	}
	if ex := s.idealExamples.Get(round); ex != nil {
		return ex
	}
	profile, err := s.repo.GetIdealProfile(ctx, round.ID)
	if err != nil {
		return nil
	}
	s.idealExamples.Ensure(round, profile)
	return s.idealExamples.Get(round)
}

func NewInstructorService(repo ports.Store, aiCustomers *AICustomerService, log *slog.Logger) *InstructorService {
	return &InstructorService{
		repo:        repo,
		aiCustomers: aiCustomers,
		stats:       NewStatsServiceWithArrivals(repo, arrivalServer(aiCustomers), log),
		log:         log,
	}
}

type ConfigResult struct {
	Round        *domain.Round
	IdealProfile domain.IdealProfile
}

func (s *InstructorService) Lobby(ctx context.Context, roundID int64) (*ports.LobbySnapshot, error) {
	return s.repo.GetLobby(ctx, roundID)
}

func (s *InstructorService) GetRound(ctx context.Context, roundID int64) (*domain.Round, error) {
	return s.repo.GetRoundByID(ctx, roundID)
}

func (s *InstructorService) GetIdealProfile(ctx context.Context, roundID int64) (domain.IdealProfile, error) {
	return s.repo.GetIdealProfile(ctx, roundID)
}

// Config persists round knobs and optional ideal profile. Missing numeric
// fields fall back to the existing round (or defaults for a new round).
func (s *InstructorService) Config(ctx context.Context, roundID int64, cfg *domain.RoundConfig, profile domain.IdealProfile) (*ConfigResult, error) {
	if err := validateRoundConfig(cfg); err != nil {
		return nil, err
	}
	if profile != nil {
		upgraded, changed := scoring.UpgradeLegacyIdealProfile(profile)
		if changed {
			// A client built for an earlier rubric (a cached page).
			s.log.Warn("ideal profile upgraded from an earlier rubric", "round_id", roundID)
			profile = upgraded
		}
		if err := scoring.ValidateIdealProfile(profile); err != nil {
			return nil, err
		}
	}
	if err := s.checkStartedRoundLock(ctx, roundID, cfg); err != nil {
		return nil, err
	}

	round, err := s.repo.InsertRoundConfig(ctx, roundID, cfg)
	if err != nil {
		return nil, err
	}

	storedProfile := domain.IdealProfile(nil)
	if profile != nil {
		if err := s.repo.UpsertIdealProfile(ctx, roundID, profile); err != nil {
			return nil, err
		}
		storedProfile = profile
	} else {
		storedProfile, err = s.repo.GetIdealProfile(ctx, roundID)
		if err != nil {
			return nil, err
		}
	}

	return &ConfigResult{Round: round, IdealProfile: storedProfile}, nil
}

// checkStartedRoundLock refuses, once a round has left CONFIGURED, to change
// market_mode or (for a LEAN round) any lean setting: the five lean fees,
// listing (cost_of_publishing), discard (cost_of_discard), customers_per_team,
// the arrival rate, the buy threshold and its jitter, and the starting
// balance included.
// Lean customers get arrival times only in StartRound, so a mode switch
// mid-round would strand them (to LEAN) or make them all shop at once (to
// CLASSIC); and the fees are read at stats time, so changing them later would
// rewrite the round's past profits. Re-sending the stored values, and every
// other field (price, budget, ...), are unaffected. Lean settings and the two
// per-joke costs on a CLASSIC round are not locked.
func (s *InstructorService) checkStartedRoundLock(ctx context.Context, roundID int64, cfg *domain.RoundConfig) error {
	existing, err := s.repo.GetRoundByID(ctx, roundID)
	if err != nil {
		if domain.IsNotFound(err) {
			return nil
		}
		return err
	}
	if existing.Status == domain.RoundConfigured {
		return nil
	}
	stored, err := domain.ParseMarketMode(string(existing.MarketMode))
	if err != nil || stored != cfg.MarketMode {
		return errStartedRoundLocked()
	}
	if stored == domain.MarketLean && leanSettingsChanged(existing, cfg) {
		return errStartedRoundLocked()
	}
	return nil
}

func errStartedRoundLocked() error {
	return domain.NewConflictError("MARKET_MODE_LOCKED: market mode and lean settings can only change before the round starts")
}

// leanSettingsChanged compares at the scale Postgres stores each column
// (setup cost, shipping fees, listing, discard and preference base
// NUMERIC(_,2); carrying cost, storage and hosting fees NUMERIC(_,4)), so a
// value that round-trips through the database counts as unchanged. The fees
// are read at stats time, so changing one after the start would rewrite the
// round's past profits. Steady-arrival customers are created as the round
// runs, so a mid-round change to the rate, threshold or jitter would make
// early and late customers play by different rules; the starting balance is
// read at stats time like the fees.
func leanSettingsChanged(r *domain.Round, cfg *domain.RoundConfig) bool {
	return r.ArrivalWindowSeconds != cfg.ArrivalWindowSeconds ||
		r.WIPLimit != cfg.WIPLimit ||
		!sameAtScale(r.SetupCostPerBatch, cfg.SetupCostPerBatch, 100) ||
		!sameAtScale(r.CarryingCostPerJokeMinute, cfg.CarryingCostPerJokeMinute, 10000) ||
		!sameAtScale(r.PreferenceBase, cfg.PreferenceBase, 100) ||
		!sameAtScale(r.ShippingFeeSmall, cfg.ShippingFeeSmall, 100) ||
		!sameAtScale(r.ShippingFeeStandard, cfg.ShippingFeeStandard, 100) ||
		!sameAtScale(r.ShippingFeeLarge, cfg.ShippingFeeLarge, 100) ||
		!sameAtScale(r.StorageFeePerJokeMinute, cfg.StorageFeePerJokeMinute, 10000) ||
		!sameAtScale(r.HostingFeePerJokeMinute, cfg.HostingFeePerJokeMinute, 10000) ||
		!sameAtScale(r.CostOfPublishing, cfg.CostOfPublishing, 100) ||
		!sameAtScale(r.CostOfDiscard, cfg.CostOfDiscard, 100) ||
		r.CustomersPerTeam != cfg.CustomersPerTeam ||
		!sameAtScale(r.CustomersPerMinutePerTeam, cfg.CustomersPerMinutePerTeam, 100) ||
		!sameAtScale(r.BuyThreshold, cfg.BuyThreshold, 100) ||
		!sameAtScale(r.Jitter, cfg.Jitter, 100) ||
		!sameAtScale(r.StartingBalance, cfg.StartingBalance, 100) ||
		r.MaxSalesPerJoke != cfg.MaxSalesPerJoke
}

func sameAtScale(a, b, scale float64) bool {
	return math.Round(a*scale) == math.Round(b*scale)
}

func validateRoundConfig(cfg *domain.RoundConfig) error {
	if cfg.BatchSize < 1 {
		return domain.NewValidationError("batch_size", "must be >= 1")
	}
	if cfg.CustomerBudget < 0 || cfg.MarketPrice < 0 || cfg.CostOfPublishing < 0 || cfg.CostOfDiscard < 0 {
		return domain.NewValidationError("config", "costs and budget must be >= 0")
	}
	if cfg.CustomerCount < 1 {
		return domain.NewValidationError("customer_count", "must be >= 1")
	}
	if cfg.FeedbackJokeCount < 1 {
		return domain.NewValidationError("feedback_joke_count", "must be >= 1")
	}
	if cfg.FeedbackPassThreshold < 0 || cfg.FeedbackPassThreshold > 1 {
		return domain.NewValidationError("feedback_pass_threshold", "must be between 0 and 1")
	}
	if cfg.BuyThreshold < 0 || cfg.BuyThreshold > scoring.MaxFit() {
		return domain.NewValidationError("buy_threshold",
			fmt.Sprintf("must be between 0 and %g (the highest possible fit)", scoring.MaxFit()))
	}
	if cfg.Jitter < 0 {
		return domain.NewValidationError("jitter", "must be >= 0")
	}
	if cfg.StartingBalance < 0 || cfg.StartingBalance > maxStartingBalance {
		return domain.NewValidationError("starting_balance", "must be between 0 and 1000000")
	}
	if cfg.SwapMargin < 0 {
		return domain.NewValidationError("swap_margin", "must be >= 0")
	}
	return validateLeanConfig(cfg)
}

// validateLeanConfig checks the lean market settings and normalises
// MarketMode in place: "" (older callers) becomes CLASSIC and the mode is
// upper-cased, so only CLASSIC or LEAN ever reach the store.
func validateLeanConfig(cfg *domain.RoundConfig) error {
	mode, err := domain.ParseMarketMode(string(cfg.MarketMode))
	if err != nil {
		return domain.NewValidationError("market_mode", "must be CLASSIC or LEAN")
	}
	cfg.MarketMode = mode
	if cfg.ArrivalWindowSeconds < 1 {
		return domain.NewValidationError("arrival_window_seconds", "must be >= 1")
	}
	if cfg.SetupCostPerBatch < 0 {
		return domain.NewValidationError("setup_cost_per_batch", "must be >= 0")
	}
	if cfg.CarryingCostPerJokeMinute < 0 {
		return domain.NewValidationError("carrying_cost_per_joke_minute", "must be >= 0")
	}
	// wip_limit 0 means "no limit".
	if cfg.WIPLimit < 0 {
		return domain.NewValidationError("wip_limit", "must be >= 0 (0 means no limit)")
	}
	if err := validateLeanFees(cfg); err != nil {
		return err
	}
	// 0 means "use the fixed customer_count".
	if cfg.CustomersPerTeam < 0 || cfg.CustomersPerTeam > maxCustomersPerTeam {
		return domain.NewValidationError("customers_per_team", "must be between 0 and 1000 (0 means use customer_count)")
	}
	// 0 means "use the arrival window".
	if cfg.CustomersPerMinutePerTeam < 0 || cfg.CustomersPerMinutePerTeam > maxCustomersPerMinutePerTeam {
		return domain.NewValidationError("customers_per_minute_per_team",
			"must be between 0 and 60 (0 means customers arrive over arrival_window_seconds)")
	}
	if cfg.MaxSalesPerJoke < 0 || cfg.MaxSalesPerJoke > maxMaxSalesPerJoke {
		return domain.NewValidationError("max_sales_per_joke", "must be between 0 and 100000 (0 means no limit)")
	}
	// The column is NUMERIC(6,2) CHECK > 1: validate the value Postgres will
	// store, so 1.001 (stored as 1.00) is a 400 rather than a DB error.
	if math.Round(cfg.PreferenceBase*100)/100 <= 1 {
		return domain.NewValidationError("preference_base", "must be > 1")
	}
	return nil
}

// maxCustomersPerTeam caps customers_per_team so a large class cannot ask for
// an unbounded number of AI customers.
const maxCustomersPerTeam = 1000

// maxCustomersPerMinutePerTeam caps the steady arrival rate (one customer a
// second per team).
const maxCustomersPerMinutePerTeam = 60

// maxMaxSalesPerJoke is far above what any class sells and well inside INT.
const maxMaxSalesPerJoke = 100_000

// maxStartingBalance keeps starting_balance well inside its NUMERIC(10,2) column.
const maxStartingBalance = 1_000_000

// validateLeanFees checks the five Lean fees: none negative, and a bigger
// shipment never ships for less (small <= standard <= large).
func validateLeanFees(cfg *domain.RoundConfig) error {
	for _, f := range []struct {
		field string
		value float64
	}{
		{"shipping_fee_small", cfg.ShippingFeeSmall},
		{"shipping_fee_standard", cfg.ShippingFeeStandard},
		{"shipping_fee_large", cfg.ShippingFeeLarge},
		{"storage_fee_per_joke_minute", cfg.StorageFeePerJokeMinute},
		{"hosting_fee_per_joke_minute", cfg.HostingFeePerJokeMinute},
	} {
		if f.value < 0 {
			return domain.NewValidationError(f.field, "must be >= 0")
		}
	}
	if cfg.ShippingFeeSmall > cfg.ShippingFeeStandard || cfg.ShippingFeeStandard > cfg.ShippingFeeLarge {
		return domain.NewValidationError("shipping_fee_standard",
			"shipping fees must rise with batch size: shipping_fee_small <= shipping_fee_standard <= shipping_fee_large")
	}
	return nil
}

// Assign creates N teams and assigns one JM + one MARKETING per team.
func (s *InstructorService) Assign(ctx context.Context, roundID int64, teamCount int) (*ports.LobbySnapshot, error) {
	if teamCount < 1 {
		return nil, domain.NewValidationError("team_count", "must be >= 1")
	}
	if _, err := s.repo.GetRoundByID(ctx, roundID); err != nil {
		return nil, err
	}

	teams, err := s.repo.EnsureTeamCount(ctx, teamCount)
	if err != nil {
		return nil, err
	}
	participants, err := s.loadAssignableParticipants(ctx)
	if err != nil {
		return nil, err
	}

	assignIdx := 0
	for _, team := range teams {
		tid := team.ID
		if err := s.assignNext(ctx, participants, &assignIdx, domain.RoleJM, &tid); err != nil {
			return nil, err
		}
		if err := s.assignNext(ctx, participants, &assignIdx, domain.RoleMarketing, &tid); err != nil {
			return nil, err
		}
		if err := s.repo.EnsureTeamRoundState(ctx, roundID, tid); err != nil {
			return nil, err
		}
	}

	if err := s.unassignRemainder(ctx, participants, assignIdx); err != nil {
		return nil, err
	}
	return s.repo.GetLobby(ctx, roundID)
}

func (s *InstructorService) loadAssignableParticipants(ctx context.Context) ([]domain.User, error) {
	waiting, err := s.repo.ListUsersByStatus(ctx, domain.ParticipantWaiting)
	if err != nil {
		return nil, err
	}
	assigned, err := s.repo.ListUsersByStatus(ctx, domain.ParticipantAssigned)
	if err != nil {
		return nil, err
	}
	participants := waiting
	participants = append(participants, assigned...)
	if len(participants) > 1 {
		r := rand.New(rand.NewSource(time.Now().UnixNano())) //nolint:gosec // shuffle only; not security-sensitive
		r.Shuffle(len(participants), func(i, j int) {
			participants[i], participants[j] = participants[j], participants[i]
		})
	}
	return participants, nil
}

func (s *InstructorService) assignNext(ctx context.Context, participants []domain.User, idx *int, role domain.Role, teamID *int64) error {
	if *idx >= len(participants) {
		return nil
	}
	u := participants[*idx]
	*idx++
	if err := s.repo.UpdateUserAssignment(ctx, u.ID, &role, teamID); err != nil {
		return err
	}
	return s.repo.MarkUserAssigned(ctx, u.ID)
}

func (s *InstructorService) unassignRemainder(ctx context.Context, participants []domain.User, from int) error {
	for i := from; i < len(participants); i++ {
		u := participants[i]
		if err := s.repo.UpdateUserAssignment(ctx, u.ID, nil, nil); err != nil {
			return err
		}
		if err := s.repo.UpdateUserStatus(ctx, u.ID, domain.ParticipantWaiting); err != nil {
			return err
		}
	}
	return nil
}

func (s *InstructorService) PatchUser(ctx context.Context, roundID, userID int64, status domain.ParticipantStatus, role *domain.Role, teamID *int64) (*ports.LobbySnapshot, error) {
	existing, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	desiredRole := existing.Role
	desiredTeamID := existing.TeamID
	if role != nil {
		desiredRole = role
	}
	if teamID != nil {
		desiredTeamID = teamID
	}
	if status == domain.ParticipantWaiting {
		desiredRole = nil
		desiredTeamID = nil
	}

	if desiredRole != nil {
		switch *desiredRole {
		case domain.RoleInstructor:
			desiredTeamID = nil
		case domain.RoleJM, domain.RoleMarketing:
			if desiredTeamID == nil {
				return nil, domain.NewValidationError("team_id", "team_id is required for JM/MARKETING roles")
			}
		default:
			return nil, domain.NewValidationError("role", "unsupported role")
		}
	}

	if err := s.repo.PatchUserInRound(ctx, roundID, userID, status, desiredRole, desiredTeamID); err != nil {
		return nil, err
	}
	return s.repo.GetLobby(ctx, roundID)
}

// StartRound activates a configured round. Ideal profile must already be set.
func (s *InstructorService) StartRound(ctx context.Context, roundID int64) (*domain.Round, error) {
	round, err := s.repo.GetRoundByID(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if round.Status == domain.RoundActive {
		return nil, domain.NewConflictError("round already active")
	}
	if round.Status == domain.RoundEnded {
		return nil, domain.NewConflictError("round already ended")
	}
	if !round.IsPractice {
		if err := s.checkPracticeNotRunning(ctx); err != nil {
			return nil, err
		}
	}

	profile, err := s.repo.GetIdealProfile(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if err := scoring.ValidateIdealProfile(profile); err != nil {
		return nil, domain.NewConflictError("ideal_profile must be configured before start")
	}

	// Size the market while the round is still CONFIGURED: if sizing fails the
	// round has not started and can be started again.
	if err := s.sizeLeanMarket(ctx, round); err != nil {
		return nil, err
	}
	// StartRound returns the row as stored, so it carries the sized count.
	round, err = s.repo.StartRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if s.aiCustomers != nil {
		if err := s.aiCustomers.GenerateCustomers(ctx, round); err != nil {
			return nil, err
		}
	}
	// The example ideal joke is written in the background: start never waits on the LLM.
	s.idealExamples.Ensure(round, profile)
	return round, nil
}

// sizeLeanMarket sizes a LEAN round's market to T, the teams with at least
// one participant assigned as JM or MARKETING right now (the lobby's teams;
// at least 1):
//
//   - steady arrivals (customers_per_minute_per_team > 0): market_teams
//     becomes T, so customers_per_minute_per_team × T arrive every minute;
//   - otherwise, customers_per_team > 0: customer_count becomes
//     customers_per_team × T.
//
// StartRound calls it before the round leaves CONFIGURED, and the size is
// stored before any customer is generated, so the instructor screens and
// stats show the real numbers. CLASSIC rounds, and a window-mode round with
// customers_per_team 0, keep the configured customer_count.
func (s *InstructorService) sizeLeanMarket(ctx context.Context, round *domain.Round) error {
	steady := round.CustomersPerMinutePerTeam > 0
	if round.MarketMode != domain.MarketLean || (!steady && round.CustomersPerTeam <= 0) {
		return nil
	}
	lobby, err := s.repo.GetLobby(ctx, round.ID)
	if err != nil {
		return err
	}
	teams := max(lobby.Summary.TeamCount, 1)
	cfg := domain.ConfigFromRound(round)
	if steady {
		if teams == round.MarketTeams {
			return nil
		}
		cfg.MarketTeams = teams
		s.log.Info("lean market sized", "round_id", round.ID,
			"customers_per_minute_per_team", round.CustomersPerMinutePerTeam, "teams", teams)
	} else {
		count := round.CustomersPerTeam * teams
		if count == round.CustomerCount {
			return nil
		}
		cfg.CustomerCount = count
		s.log.Info("lean market sized", "round_id", round.ID, "customers_per_team", round.CustomersPerTeam,
			"teams", teams, "customer_count", count)
	}
	_, err = s.repo.UpdateRoundConfig(ctx, round.ID, &cfg)
	return err
}

func (s *InstructorService) EndRound(ctx context.Context, roundID int64) (*domain.Round, error) {
	round, err := s.repo.GetRoundByID(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if round.Status != domain.RoundActive {
		return nil, domain.NewConflictError("round not active")
	}
	s.serveArrivalsBeforeEnd(ctx, round)
	return s.repo.EndRound(ctx, roundID)
}

// serveArrivalsBeforeEnd lets Lean customers who arrived since the last poll
// shop before the round ends; once it is ENDED, ServeArrivals is a no-op and
// they would never be served. A failure is logged and never blocks ending the
// round. CLASSIC rounds skip this entirely.
func (s *InstructorService) serveArrivalsBeforeEnd(ctx context.Context, round *domain.Round) {
	if s.aiCustomers == nil || !round.MarketMode.IsLean() {
		return
	}
	if err := s.aiCustomers.ServeArrivals(ctx, round.ID, time.Now().UTC()); err != nil {
		s.log.Error("serve arrivals before end round", "round_id", round.ID, "error", err)
	}
}

func (s *InstructorService) SetPopupState(ctx context.Context, roundID int64, isActive bool) (*domain.Round, error) {
	return s.repo.SetRoundPopupState(ctx, roundID, isActive)
}

func (s *InstructorService) Stats(ctx context.Context, roundID int64) (*ports.RoundStats, error) {
	return s.stats.GetRoundStats(ctx, roundID)
}

// LeanCharts returns the lean charts of a LEAN round, every team.
func (s *InstructorService) LeanCharts(ctx context.Context, roundID int64) (*LeanCharts, error) {
	return s.stats.GetLeanCharts(ctx, roundID)
}

func (s *InstructorService) DeleteUser(ctx context.Context, roundID, userID int64) error {
	_ = roundID
	return s.repo.DeleteUser(ctx, userID)
}

// MergeConfig overlays non-nil DTO fields onto a base RoundConfig.
func MergeConfig(base *domain.RoundConfig, overlay *PartialRoundConfig) domain.RoundConfig {
	cfg := *base
	if overlay.CustomerBudget != nil {
		cfg.CustomerBudget = *overlay.CustomerBudget
	}
	if overlay.BatchSize != nil {
		cfg.BatchSize = *overlay.BatchSize
	}
	if overlay.MarketPrice != nil {
		cfg.MarketPrice = *overlay.MarketPrice
	}
	if overlay.CostOfPublishing != nil {
		cfg.CostOfPublishing = *overlay.CostOfPublishing
	}
	if overlay.CostOfDiscard != nil {
		cfg.CostOfDiscard = *overlay.CostOfDiscard
	}
	if overlay.CustomerCount != nil {
		cfg.CustomerCount = *overlay.CustomerCount
	}
	if overlay.BuyThreshold != nil {
		cfg.BuyThreshold = *overlay.BuyThreshold
	}
	if overlay.Jitter != nil {
		cfg.Jitter = *overlay.Jitter
	}
	if overlay.SwapMargin != nil {
		cfg.SwapMargin = *overlay.SwapMargin
	}
	if overlay.FeedbackJokeCount != nil {
		cfg.FeedbackJokeCount = *overlay.FeedbackJokeCount
	}
	if overlay.FeedbackPassThreshold != nil {
		cfg.FeedbackPassThreshold = *overlay.FeedbackPassThreshold
	}
	// MarketMode is copied raw; validateRoundConfig parses and normalises it
	// so an unknown value becomes a market_mode validation error.
	if overlay.MarketMode != nil {
		cfg.MarketMode = domain.MarketMode(*overlay.MarketMode)
	}
	if overlay.ArrivalWindowSeconds != nil {
		cfg.ArrivalWindowSeconds = *overlay.ArrivalWindowSeconds
	}
	if overlay.SetupCostPerBatch != nil {
		cfg.SetupCostPerBatch = *overlay.SetupCostPerBatch
	}
	if overlay.CarryingCostPerJokeMinute != nil {
		cfg.CarryingCostPerJokeMinute = *overlay.CarryingCostPerJokeMinute
	}
	if overlay.WIPLimit != nil {
		cfg.WIPLimit = *overlay.WIPLimit
	}
	if overlay.PreferenceBase != nil {
		cfg.PreferenceBase = *overlay.PreferenceBase
	}
	if overlay.ShippingFeeSmall != nil {
		cfg.ShippingFeeSmall = *overlay.ShippingFeeSmall
	}
	if overlay.ShippingFeeStandard != nil {
		cfg.ShippingFeeStandard = *overlay.ShippingFeeStandard
	}
	if overlay.ShippingFeeLarge != nil {
		cfg.ShippingFeeLarge = *overlay.ShippingFeeLarge
	}
	if overlay.StorageFeePerJokeMinute != nil {
		cfg.StorageFeePerJokeMinute = *overlay.StorageFeePerJokeMinute
	}
	if overlay.HostingFeePerJokeMinute != nil {
		cfg.HostingFeePerJokeMinute = *overlay.HostingFeePerJokeMinute
	}
	if overlay.CustomersPerTeam != nil {
		cfg.CustomersPerTeam = *overlay.CustomersPerTeam
	}
	if overlay.CustomersPerMinutePerTeam != nil {
		cfg.CustomersPerMinutePerTeam = *overlay.CustomersPerMinutePerTeam
	}
	if overlay.StartingBalance != nil {
		cfg.StartingBalance = *overlay.StartingBalance
	}
	if overlay.MaxSalesPerJoke != nil {
		cfg.MaxSalesPerJoke = *overlay.MaxSalesPerJoke
	}
	return cfg
}

// PartialRoundConfig carries optional config fields from the wire.
type PartialRoundConfig struct {
	CustomerBudget        *float64
	BatchSize             *int
	MarketPrice           *float64
	CostOfPublishing      *float64
	CostOfDiscard         *float64
	CustomerCount         *int
	BuyThreshold          *float64
	Jitter                *float64
	SwapMargin            *float64
	FeedbackJokeCount     *int
	FeedbackPassThreshold *float64

	// Lean market mode settings. nil keeps the existing value.
	MarketMode                *string
	ArrivalWindowSeconds      *int
	SetupCostPerBatch         *float64
	CarryingCostPerJokeMinute *float64
	WIPLimit                  *int // 0 means no limit
	PreferenceBase            *float64

	// Lean fees. nil keeps the existing value.
	ShippingFeeSmall        *float64
	ShippingFeeStandard     *float64
	ShippingFeeLarge        *float64
	StorageFeePerJokeMinute *float64
	HostingFeePerJokeMinute *float64

	// CustomersPerTeam: nil keeps the existing value; 0 means fixed count.
	CustomersPerTeam *int
	// CustomersPerMinutePerTeam: nil keeps the existing value; 0 means the
	// arrival window.
	CustomersPerMinutePerTeam *float64
	// StartingBalance: nil keeps the existing value.
	StartingBalance *float64
	// MaxSalesPerJoke: nil keeps the existing value; 0 means no limit.
	MaxSalesPerJoke *int
}
