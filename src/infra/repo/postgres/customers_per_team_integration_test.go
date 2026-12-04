//go:build integration

// customers_per_team (migration 0006), steady arrivals and the starting
// balance (0008, 0009) and the defaults against a real Postgres. Run with
//
//	JF_TEST_ALLOW_RESET=1 JF_TEST_DATABASE_URL=postgres://… go test -tags integration ./src/infra/repo/postgres/
//
// The database must already be migrated to 0009; the tests apply nothing. The
// round-trip test inserts its own round and deletes it afterwards. The Reset
// Game and start tests delete ALL game data, so they need JF_TEST_ALLOW_RESET=1
// and must only ever run against a throwaway database.
package postgres

import (
	"context"
	"io"
	"log/slog"
	"math/rand"
	"os"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/usecase"
	"jokefactory/src/core/usecase/testutil"
)

func TestCustomersPerTeamColumnRoundTripIntegration(t *testing.T) {
	ctx := context.Background()
	pool, repo := feesPool(t)
	var roundID int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(round_id), 0) + 1000 FROM rounds`).Scan(&roundID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM rounds WHERE round_id = $1`, roundID); err != nil {
			t.Errorf("cleanup round %d: %v", roundID, err)
		}
	})

	cfg := domain.DefaultRoundConfigFor(1)
	inserted, err := repo.InsertRoundConfig(ctx, roundID, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	if domain.ConfigFromRound(inserted) != cfg {
		t.Fatalf("inserted %+v; want %+v", domain.ConfigFromRound(inserted), cfg)
	}
	cfg.CustomersPerTeam, cfg.CustomersPerMinutePerTeam, cfg.MarketTeams, cfg.StartingBalance = 18, 1.5, 3, 12.5
	if _, err := repo.UpdateRoundConfig(ctx, roundID, &cfg); err != nil {
		t.Fatal(err)
	}
	read, err := repo.GetRoundByID(ctx, roundID)
	if err != nil {
		t.Fatal(err)
	}
	if domain.ConfigFromRound(read) != cfg {
		t.Fatalf("after update %+v; want %+v", domain.ConfigFromRound(read), cfg)
	}
	// The columns reject a negative value even if the API did not.
	for _, col := range []string{"customers_per_team", "customers_per_minute_per_team", "market_teams", "starting_balance"} {
		if _, err := pool.Exec(ctx, `UPDATE rounds SET `+col+` = -1 WHERE round_id = $1`, roundID); err == nil {
			t.Fatalf("%s -1 was accepted; want the CHECK constraint to refuse it", col)
		}
	}
}

func TestResetGameGivesTheDefaultsIntegration(t *testing.T) {
	if os.Getenv("JF_TEST_ALLOW_RESET") != "1" {
		t.Skip("JF_TEST_ALLOW_RESET=1 not set: Reset Game would delete all game data")
	}
	ctx := context.Background()
	_, repo := feesPool(t)
	for _, n := range []int64{1, 2} {
		cfg := domain.DefaultRoundConfigFor(int(n))
		cfg.CustomersPerTeam, cfg.BuyThreshold, cfg.PreferenceBase, cfg.StorageFeePerJokeMinute = 3, 6, 2, 0.4
		cfg.CustomersPerMinutePerTeam, cfg.MarketTeams, cfg.StartingBalance = 4, 7, 50
		if _, err := repo.InsertRoundConfig(ctx, n, &cfg); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.ResetGame(ctx); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int64{1, 2} {
		rd, err := repo.GetRoundByID(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		if domain.ConfigFromRound(rd) != domain.DefaultRoundConfigFor(int(n)) {
			t.Errorf("round %d after reset: %+v; want the defaults", n, domain.ConfigFromRound(rd))
		}
	}
}

// Starting a window-mode LEAN round with three staffed teams stores
// customer_count 18 × 3 = 54 in SQL and generates 54 ai_customers rows.
func TestStartRoundStoresCustomersPerTeamCountIntegration(t *testing.T) {
	if os.Getenv("JF_TEST_ALLOW_RESET") != "1" {
		t.Skip("JF_TEST_ALLOW_RESET=1 not set: the test resets the game")
	}
	ctx := context.Background()
	pool, repo := feesPool(t)
	cfg := domain.DefaultRoundConfigFor(1)
	cfg.CustomersPerMinutePerTeam, cfg.CustomersPerTeam = 0, 18
	if _, err := repo.InsertRoundConfig(ctx, 1, &cfg); err != nil {
		t.Fatal(err)
	}
	if err := repo.ResetGame(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := repo.ResetGame(ctx); err != nil {
			t.Errorf("cleanup reset: %v", err)
		}
	})

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ai := usecase.NewAICustomerService(repo, rand.New(rand.NewSource(1)), log) //nolint:gosec
	instructor := usecase.NewInstructorService(repo, ai, log)
	session := usecase.NewSessionService(repo, log)
	for _, name := range []string{"cpt-a", "cpt-b", "cpt-c", "cpt-d", "cpt-e", "cpt-f"} {
		if _, err := session.Join(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := instructor.Assign(ctx, 1, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := instructor.Config(ctx, 1, &cfg, testutil.ValidIdealProfile()); err != nil {
		t.Fatal(err)
	}
	round, err := instructor.StartRound(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var stored, perTeam, customers int
	if err := pool.QueryRow(ctx, `
		SELECT r.customer_count, r.customers_per_team,
		       (SELECT COUNT(*) FROM ai_customers c WHERE c.round_id = r.round_id)
		FROM rounds r WHERE r.round_id = 1`).Scan(&stored, &perTeam, &customers); err != nil {
		t.Fatal(err)
	}
	if round.CustomerCount != 54 || stored != 54 || perTeam != 18 || customers != 54 {
		t.Fatalf("returned customer_count %d, stored %d, customers_per_team %d, ai_customers %d; want 54, 54, 18, 54",
			round.CustomerCount, stored, perTeam, customers)
	}
}

// Starting a steady-arrival round with three staffed teams stores
// market_teams 3 and creates no customer; arrivals are then created once
// each, however often they are inserted.
func TestStartRoundSteadyArrivalsIntegration(t *testing.T) {
	if os.Getenv("JF_TEST_ALLOW_RESET") != "1" {
		t.Skip("JF_TEST_ALLOW_RESET=1 not set: the test resets the game")
	}
	ctx := context.Background()
	_, repo := feesPool(t)
	if err := repo.ResetGame(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := repo.ResetGame(ctx); err != nil {
			t.Errorf("cleanup reset: %v", err)
		}
	})

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ai := usecase.NewAICustomerService(repo, rand.New(rand.NewSource(1)), log) //nolint:gosec
	instructor := usecase.NewInstructorService(repo, ai, log)
	session := usecase.NewSessionService(repo, log)
	for _, name := range []string{"sa-a", "sa-b", "sa-c", "sa-d", "sa-e", "sa-f"} {
		if _, err := session.Join(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := instructor.Assign(ctx, 1, 3); err != nil {
		t.Fatal(err)
	}
	cfg := domain.DefaultRoundConfigFor(1)
	if _, err := instructor.Config(ctx, 1, &cfg, testutil.ValidIdealProfile()); err != nil {
		t.Fatal(err)
	}
	round, err := instructor.StartRound(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	customers, err := repo.ListAICustomers(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if round.MarketTeams != 3 || len(customers) != 0 {
		t.Fatalf("market_teams %d, %d customers at start; want 3 and 0", round.MarketTeams, len(customers))
	}

	// One minute in, 2 × 3 = 6 have arrived. A second poll at the same
	// instant, and a duplicate insert, add nobody.
	at := round.StartedAt.Add(60 * time.Second)
	for i := 0; i < 2; i++ {
		if err := ai.ServeArrivals(ctx, 1, at); err != nil {
			t.Fatal(err)
		}
	}
	seq, at1 := 1, round.StartedAt.Add(10*time.Second)
	dup := []domain.AICustomer{{PersonalThreshold: 4, StartingBudget: 5, RemainingBudget: 5, ArrivesAt: &at1, ArrivalSeq: &seq}}
	if err := repo.InsertArrivals(ctx, 1, dup); err != nil {
		t.Fatal(err)
	}
	last, err := repo.LastArrivalSeq(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	customers, err = repo.ListAICustomers(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if last != 6 || len(customers) != 6 {
		t.Fatalf("last arrival %d, %d customers; want 6 and 6", last, len(customers))
	}
}
