package usecase

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/usecase/testutil"
)

// A team's balance is the round's starting balance plus its profit, on the
// leaderboard and on the team's own summary.
func TestStatsBalanceIsStartingBalancePlusProfit(t *testing.T) {
	st := testutil.NewStore()
	round, teamID := seedLeanStatsFixture(t, st)
	cfg := domain.ConfigFromRound(round)
	cfg.StartingBalance = 20
	if _, err := st.UpdateRoundConfig(context.Background(), round.ID, &cfg); err != nil {
		t.Fatal(err)
	}
	svc := NewStatsService(st, slog.Default())
	now := round.StartedAt.Add(16 * time.Minute)
	st.Now = func() time.Time { return now }
	approx := func(got, want float64) bool { return math.Abs(got-want) < 0.005 }

	stats, err := svc.GetRoundStats(context.Background(), round.ID)
	if err != nil {
		t.Fatal(err)
	}
	row := stats.Leaderboard[0]
	if !approx(row.Profit, -3.40) || !approx(row.Balance, 16.60) {
		t.Fatalf("leaderboard profit %.2f balance %.2f; want -3.40 and 16.60", row.Profit, row.Balance)
	}
	sum, err := svc.GetTeamSummary(context.Background(), round.ID, teamID)
	if err != nil {
		t.Fatal(err)
	}
	if !approx(sum.Balance, 16.60) {
		t.Fatalf("summary balance %.2f; want 16.60", sum.Balance)
	}
}

func newTestInstructor(st *testutil.Store) *InstructorService {
	return NewInstructorService(st, nil, slog.Default())
}

func TestConfigValidatesMarketSettings(t *testing.T) {
	for _, tc := range []struct {
		field  string
		mutate func(*domain.RoundConfig)
	}{
		{"buy_threshold", func(c *domain.RoundConfig) { c.BuyThreshold = 6.01 }},
		{"buy_threshold", func(c *domain.RoundConfig) { c.BuyThreshold = -0.5 }},
		{"starting_balance", func(c *domain.RoundConfig) { c.StartingBalance = -1 }},
		{"max_sales_per_joke", func(c *domain.RoundConfig) { c.MaxSalesPerJoke = -1 }},
		{"max_sales_per_joke", func(c *domain.RoundConfig) { c.MaxSalesPerJoke = 100_001 }},
		{"customers_per_minute_per_team", func(c *domain.RoundConfig) { c.CustomersPerMinutePerTeam = -1 }},
		{"customers_per_minute_per_team", func(c *domain.RoundConfig) { c.CustomersPerMinutePerTeam = 61 }},
	} {
		cfg := domain.DefaultRoundConfig()
		tc.mutate(&cfg)
		_, err := newTestInstructor(testutil.NewStore()).Config(context.Background(), 1, &cfg, nil)
		var de *domain.DomainError
		if !errors.As(err, &de) || de.Field != tc.field {
			t.Fatalf("%+v: %v; want a validation error on %s", cfg, err, tc.field)
		}
	}
	cfg := domain.DefaultRoundConfig()
	cfg.BuyThreshold, cfg.StartingBalance, cfg.CustomersPerMinutePerTeam = 6, 0, 0
	if _, err := newTestInstructor(testutil.NewStore()).Config(context.Background(), 1, &cfg, nil); err != nil {
		t.Fatalf("threshold 6, balance 0, window arrivals: %v", err)
	}
}

func TestConfigLocksMarketSettingsOnceStarted(t *testing.T) {
	for name, mutate := range map[string]func(*domain.RoundConfig){
		"buy threshold":    func(c *domain.RoundConfig) { c.BuyThreshold = 3 },
		"jitter":           func(c *domain.RoundConfig) { c.Jitter = 0.25 },
		"sales per joke":   func(c *domain.RoundConfig) { c.MaxSalesPerJoke = 0 },
		"starting balance": func(c *domain.RoundConfig) { c.StartingBalance = 30 },
		"arrival rate":     func(c *domain.RoundConfig) { c.CustomersPerMinutePerTeam = 3 },
	} {
		t.Run(name, func(t *testing.T) {
			st := testutil.NewStore()
			svc := newTestInstructor(st)
			ctx := context.Background()
			cfg := domain.DefaultRoundConfig()
			if _, err := svc.Config(ctx, 1, &cfg, testutil.ValidIdealProfile()); err != nil {
				t.Fatal(err)
			}
			started, err := svc.StartRound(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			same := domain.ConfigFromRound(started)
			if _, err := svc.Config(ctx, 1, &same, nil); err != nil {
				t.Fatalf("re-sending the stored settings: %v", err)
			}
			changed := domain.ConfigFromRound(started)
			mutate(&changed)
			_, err = svc.Config(ctx, 1, &changed, nil)
			var de *domain.DomainError
			if !domain.IsConflict(err) || !errors.As(err, &de) || !strings.Contains(de.Message, "MARKET_MODE_LOCKED") {
				t.Fatalf("want a MARKET_MODE_LOCKED conflict, got %v", err)
			}
		})
	}
}

// StartRound sizes steady arrivals to the staffed teams (at least 1) and
// creates no customers up front.
func TestStartRoundSizesSteadyArrivals(t *testing.T) {
	st := testutil.NewStore()
	svc := NewInstructorService(st, NewAICustomerService(st, nil, slog.Default()), slog.Default())
	ctx := context.Background()
	cfg := domain.DefaultRoundConfig()
	if _, err := svc.Config(ctx, 1, &cfg, testutil.ValidIdealProfile()); err != nil {
		t.Fatal(err)
	}
	started, err := svc.StartRound(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if started.MarketTeams != 1 || started.CustomersPerMinutePerTeam != 2 {
		t.Fatalf("started round: %d market teams, %v per minute; want 1 and 2",
			started.MarketTeams, started.CustomersPerMinutePerTeam)
	}
	if n := len(mustList(t, st, 1)); n != 0 {
		t.Fatalf("%d customers at start; want 0", n)
	}
}

// A client built for the twelve-dimension rubric still configures a round:
// its profile is upgraded to the six dimensions.
func TestConfigUpgradesALegacyIdealProfile(t *testing.T) {
	st := testutil.NewStore()
	cfg := domain.DefaultRoundConfig()
	legacy := domain.IdealProfile{
		domain.DimLength: "Medium", domain.DimTopic: "Work", domain.DimComplexity: "Very simple",
		domain.DimWordplay: "Light", "FRESHNESS": "Timeless", "HUMOR_STYLE": "Pun", "ENERGY": "High",
	}
	res, err := newTestInstructor(st).Config(context.Background(), 1, &cfg, legacy)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.IdealProfile{
		domain.DimLength: "Medium", domain.DimTopic: "Work", domain.DimComplexity: "Simple",
		domain.DimWordplay: "Medium", domain.DimHumorStyle: "Pun",
	}
	if len(res.IdealProfile) != len(want) {
		t.Fatalf("stored %v; want %v", res.IdealProfile, want)
	}
	for d, c := range want {
		if res.IdealProfile[d] != c {
			t.Fatalf("stored %v; want %v", res.IdealProfile, want)
		}
	}
}
