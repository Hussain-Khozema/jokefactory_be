//go:build integration

// Customer topics against a real Postgres: the columns the shelf, the claim and
// the topic counts read. Deletes ALL game data (see practiceRepo).
package postgres

import (
	"context"
	"reflect"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
)

func TestCustomerTopicsIntegration(t *testing.T) {
	ctx := context.Background()
	repo, exec := practiceRepo(t)
	teams, err := repo.EnsureTeamCount(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	team := teams[0].ID
	if err := repo.UpsertIdealProfile(ctx, 1, domain.IdealProfile{domain.DimTopic: "Work|Animals|Food"}); err != nil {
		t.Fatal(err)
	}
	if p, err := repo.GetIdealProfile(ctx, 1); err != nil || p[domain.DimTopic] != "Work|Animals|Food" {
		t.Fatalf("stored topics %v, %v", p, err)
	}
	if _, err := repo.StartRound(ctx, 1); err != nil {
		t.Fatal(err)
	}
	batch, err := repo.CreateBatch(ctx, 1, team, []string{"a joke about a dog at work"}, "")
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE jokes SET publish_status = 'PUBLISHED', published_at = now() WHERE batch_id = $1`, batch.ID)
	stored, err := repo.GetBatchWithJokes(ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	joke := stored.Jokes[0].ID
	if err := repo.PersistJokeFits(ctx, []ports.JokeFitMaterialization{{
		JokeID: joke, RoundID: 1, TrueFit: 4.5, JokeCount: 1,
		Categories: map[domain.Dimension]string{domain.DimTopic: "Animals|Work"},
		DimFits:    map[domain.Dimension]float64{domain.DimTopic: 1},
	}}); err != nil {
		t.Fatal(err)
	}

	shelf, err := repo.ListPublishedCandidates(ctx, 1)
	if err != nil || len(shelf) != 1 || shelf[0].Topics != "Animals|Work" || shelf[0].TopicFit != 1 || shelf[0].TrueFit != 4.5 {
		t.Fatalf("shelf %+v, %v", shelf, err)
	}

	past, one, two := time.Now().Add(-time.Minute), 1, 2
	later := time.Now().Add(time.Hour)
	three := 3
	if err := repo.InsertArrivals(ctx, 1, []domain.AICustomer{
		{PersonalThreshold: 4, StartingBudget: 5, RemainingBudget: 5, ArrivesAt: &past, ArrivalSeq: &one, Topic: "Work"},
		{PersonalThreshold: 4, StartingBudget: 5, RemainingBudget: 5, ArrivesAt: &past, ArrivalSeq: &two, Topic: "Animals"},
		{PersonalThreshold: 4, StartingBudget: 5, RemainingBudget: 5, ArrivesAt: &later, ArrivalSeq: &three, Topic: "Food"},
	}); err != nil {
		t.Fatal(err)
	}
	due, err := repo.ClaimDueCustomers(ctx, 1, time.Now())
	if err != nil || len(due) != 2 {
		t.Fatalf("claimed %+v, %v; want the two who have arrived", due, err)
	}
	for _, c := range due {
		if c.Topic != "Work" && c.Topic != "Animals" {
			t.Fatalf("claimed customer lost its topic: %+v", c)
		}
		if err := repo.BuyJoke(ctx, 1, c.ID, joke, team, 2, 0); err != nil {
			t.Fatal(err)
		}
	}

	counts, err := repo.TopicCounts(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"Work": 1, "Animals": 1}; !reflect.DeepEqual(counts.Customers, want) {
		t.Errorf("customers %v; want %v (Food has not arrived)", counts.Customers, want)
	}
	if want := map[string]int{"Animals|Work": 1}; !reflect.DeepEqual(counts.Jokes, want) {
		t.Errorf("jokes %v; want %v", counts.Jokes, want)
	}
	if len(counts.Sales) != 2 || counts.Sales[0].Count != 1 || counts.Sales[0].JokeTopics != "Animals|Work" {
		t.Errorf("sales %+v; want one to each customer", counts.Sales)
	}
}
