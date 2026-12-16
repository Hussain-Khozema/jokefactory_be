//go:build integration

// The practice round and the walkthrough column against a real Postgres. These
// tests delete ALL game data, so they need JF_TEST_ALLOW_RESET=1 as well as
// JF_TEST_DATABASE_URL, and must only ever run against a throwaway database.
package postgres

import (
	"context"
	"os"
	"testing"

	"jokefactory/src/core/domain"
)

func practiceRepo(t *testing.T) (*Repositories, func(sql string, args ...any)) {
	t.Helper()
	if os.Getenv("JF_TEST_ALLOW_RESET") != "1" {
		t.Skip("JF_TEST_ALLOW_RESET not set")
	}
	pool, repo := feesPool(t)
	ctx := context.Background()
	if err := repo.ResetGame(ctx); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 2; n++ {
		cfg := domain.DefaultRoundConfigFor(n)
		if _, err := repo.InsertRoundConfig(ctx, int64(n), &cfg); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = repo.ResetGame(ctx) })
	return repo, func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPracticeRoundIntegration(t *testing.T) {
	ctx := context.Background()
	repo, exec := practiceRepo(t)
	if _, err := repo.EnsureTeamCount(ctx, 1); err != nil {
		t.Fatal(err)
	}
	cfg := domain.DefaultRoundConfigFor(1)
	cfg.MarketPrice = 3

	// A row left CONFIGURED by a failed start does not use up the practice.
	for i := 0; i < 2; i++ {
		rd, err := repo.InsertPracticeRound(ctx, &cfg)
		if err != nil {
			t.Fatal(err)
		}
		if !rd.IsPractice || rd.RoundNumber != 1 || rd.ID != domain.PracticeRoundID || rd.MarketPrice != 3 {
			t.Fatalf("practice round %+v", rd)
		}
	}
	if _, err := repo.StartRound(ctx, domain.PracticeRoundID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.InsertPracticeRound(ctx, &cfg); !domain.IsConflict(err) {
		t.Fatalf("second practice: %v; want a conflict", err)
	}

	rounds, err := repo.ListRounds(ctx)
	if err != nil || len(rounds) != 2 {
		t.Fatalf("listed %d rounds, %v; want the game's 2", len(rounds), err)
	}
	if latest, err := repo.GetLatestRound(ctx); err != nil || latest.ID != 2 {
		t.Fatalf("latest round %+v, %v; want 2", latest, err)
	}

	status := func() domain.RoundStatus {
		t.Helper()
		if err := repo.EndExpiredPractice(ctx); err != nil {
			t.Fatal(err)
		}
		rd, err := repo.GetRoundByID(ctx, domain.PracticeRoundID)
		if err != nil {
			t.Fatal(err)
		}
		if rd.Status == domain.RoundEnded && rd.EndedAt.Sub(*rd.StartedAt) != domain.PracticeDuration {
			t.Errorf("practice lasted %v", rd.EndedAt.Sub(*rd.StartedAt))
		}
		return rd.Status
	}
	const rewind = `UPDATE rounds SET started_at = now() - make_interval(secs => $1) WHERE is_practice`
	exec(rewind, 298.0)
	if s := status(); s != domain.RoundActive {
		t.Fatalf("at 298 s: %s", s)
	}
	exec(rewind, 300.0)
	if s := status(); s != domain.RoundEnded {
		t.Fatalf("at 300 s: %s", s)
	}
	// A game round that has run longer is never touched.
	if _, err := repo.StartRound(ctx, 1); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE rounds SET started_at = now() - interval '1 hour' WHERE round_id = 1`)
	_ = status()
	if rd, err := repo.GetRoundByID(ctx, 1); err != nil || rd.Status != domain.RoundActive {
		t.Fatalf("Round 1 after an hour: %+v, %v", rd, err)
	}

	if err := repo.ResetGame(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetRoundByID(ctx, domain.PracticeRoundID); !domain.IsNotFound(err) {
		t.Fatalf("practice after Reset Game: %v; want not found", err)
	}
}

func TestWalkthroughColumnIntegration(t *testing.T) {
	ctx := context.Background()
	repo, _ := practiceRepo(t)
	teams, err := repo.EnsureTeamCount(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	u, err := repo.CreateUser(ctx, "walker")
	if err != nil {
		t.Fatal(err)
	}
	jm, mk, team := domain.RoleJM, domain.RoleMarketing, teams[0].ID
	seat := func(role *domain.Role) {
		t.Helper()
		if err := repo.PatchUserInRound(ctx, 1, u.ID, domain.ParticipantAssigned, role, &team); err != nil {
			t.Fatal(err)
		}
	}
	want := func(when string, s domain.WalkthroughStatus) {
		t.Helper()
		members, err := repo.ListTeamMembers(ctx, team)
		if err != nil || len(members) != 1 || members[0].Walkthrough != s {
			t.Fatalf("%s: %+v, %v; want %q", when, members, err, s)
		}
	}
	seat(&jm)
	want("seated", domain.WalkthroughNone)
	if err := repo.SetWalkthrough(ctx, u.ID, domain.WalkthroughDone); err != nil {
		t.Fatal(err)
	}
	seat(&jm)
	want("same role again", domain.WalkthroughDone)
	if err := repo.UpdateUserAssignment(ctx, u.ID, &jm, &team); err != nil {
		t.Fatal(err)
	}
	want("auto-assigned the same role", domain.WalkthroughDone)
	seat(&mk)
	want("new role", domain.WalkthroughNone)
	if err := repo.SetWalkthrough(ctx, u.ID+999, domain.WalkthroughDone); !domain.IsNotFound(err) {
		t.Fatalf("unknown user: %v", err)
	}
}
