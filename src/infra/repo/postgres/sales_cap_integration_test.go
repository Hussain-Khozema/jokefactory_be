//go:build integration

// The limit on sales per joke against a real Postgres, where many polls buy at
// once. Deletes ALL game data (see practiceRepo).
package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
)

func TestSalesCapIntegration(t *testing.T) {
	ctx := context.Background()
	repo, exec := practiceRepo(t)
	teams, err := repo.EnsureTeamCount(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 7
	cfg := domain.DefaultRoundConfigFor(1)
	cfg.MaxSalesPerJoke = limit
	if rd, err := repo.UpdateRoundConfig(ctx, 1, &cfg); err != nil || rd.MaxSalesPerJoke != limit {
		t.Fatalf("stored limit %+v, %v", rd, err)
	}
	if _, err := repo.StartRound(ctx, 1); err != nil {
		t.Fatal(err)
	}
	// publish releases one joke text for a team and returns its id.
	publish := func(team int64, text string) int64 {
		t.Helper()
		b, err := repo.CreateBatch(ctx, 1, team, []string{text}, "")
		if err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE jokes SET publish_status = 'PUBLISHED', published_at = now() WHERE batch_id = $1`, b.ID)
		stored, err := repo.GetBatchWithJokes(ctx, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		id := stored.Jokes[0].ID
		if err := repo.PersistJokeFits(ctx, []ports.JokeFitMaterialization{{JokeID: id, RoundID: 1, TrueFit: 5, JokeCount: 1}}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	hit := publish(teams[0].ID, "Why did the dog\n go to work?")
	copied := publish(teams[0].ID, "  why did THE dog go  to work? ")
	rival := publish(teams[1].ID, "Why did the dog go to work?")

	const customers = 40
	past := time.Now().Add(-time.Minute)
	cs := make([]domain.AICustomer, customers)
	for i := range cs {
		seq := i + 1
		cs[i] = domain.AICustomer{PersonalThreshold: 3, StartingBudget: 5, RemainingBudget: 5, ArrivesAt: &past, ArrivalSeq: &seq}
	}
	if err := repo.InsertArrivals(ctx, 1, cs); err != nil {
		t.Fatal(err)
	}
	due, err := repo.ClaimDueCustomers(ctx, 1, time.Now())
	if err != nil || len(due) != customers {
		t.Fatalf("claimed %d, %v", len(due), err)
	}

	// Every customer tries all three at once.
	var wg sync.WaitGroup
	errs := make(chan error, customers*3)
	for _, c := range due {
		for joke, team := range map[int64]int64{hit: teams[0].ID, copied: teams[0].ID, rival: teams[1].ID} {
			wg.Add(1)
			go func(customer, joke, team int64) {
				defer wg.Done()
				if err := repo.BuyJoke(ctx, 1, customer, joke, team, 1, limit); err != nil && !errors.Is(err, ports.ErrSoldOut) {
					errs <- err
				}
			}(c.ID, joke, team)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("purchase: %v", err)
	}

	market, err := repo.ListMarket(ctx, 1)
	if err != nil || len(market) != 3 {
		t.Fatalf("market %+v, %v", market, err)
	}
	sold := map[int64]int{}
	for _, m := range market {
		sold[m.JokeID] = m.SoldCount
		if !m.SoldOut {
			t.Errorf("market: joke %d (%d sales) not sold out", m.JokeID, m.SoldCount)
		}
	}
	if sold[hit]+sold[copied] != limit || sold[rival] != limit {
		t.Fatalf("sold %v; want %d over the two copies and %d for the rival", sold, limit, limit)
	}
	if shelf, err := repo.ListPublishedCandidates(ctx, 1); err != nil || len(shelf) != 0 {
		t.Errorf("shelf %+v, %v; want it empty", shelf, err)
	}

	discarded := publish(teams[0].ID, "why did the dog go to work?")
	exec(`UPDATE jokes SET publish_status = 'DISCARDED' WHERE joke_id = $1`, discarded)
	batches, err := repo.ListBatchesByTeam(ctx, 1, teams[0].ID)
	if err != nil || len(batches) != 3 {
		t.Fatalf("batches %+v, %v", batches, err)
	}
	for _, b := range batches {
		if j := b.Jokes[0]; j.SoldOut != (j.ID != discarded) || j.SoldCount != sold[j.ID] {
			t.Errorf("batch listing: %+v; market sold %d", j, sold[j.ID])
		}
	}
	feedback, err := repo.ListTeamFeedbackJokes(ctx, 1, teams[0].ID, 0)
	if err != nil || len(feedback) != 2 || !feedback[0].SoldOut || !feedback[1].SoldOut {
		t.Errorf("feedback %+v, %v; want both copies sold out", feedback, err)
	}

	// No limit: the same shelf is for sale again.
	cfg.MaxSalesPerJoke = 0
	if _, err := repo.UpdateRoundConfig(ctx, 1, &cfg); err != nil {
		t.Fatal(err)
	}
	if shelf, err := repo.ListPublishedCandidates(ctx, 1); err != nil || len(shelf) != 3 {
		t.Errorf("without a limit the shelf is %+v, %v; want all 3", shelf, err)
	}
}
