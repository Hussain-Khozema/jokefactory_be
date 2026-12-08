package usecase_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
	"jokefactory/src/core/usecase"
	"jokefactory/src/core/usecase/testutil"
	"jokefactory/src/infra/llm"
	"jokefactory/src/infra/worker"
)

// classifyOneJoke starts a round on the test ideal, has Marketing release one
// joke, and classifies it with a stub that reads it as cats with jokeCount
// jokes in its text. It returns the store, the round id and the joke id.
func classifyOneJoke(t *testing.T, cats func(domain.IdealProfile) map[domain.Dimension]string, jokeCount int) (*testutil.Store, int64) {
	t.Helper()
	ctx := context.Background()
	store := testutil.NewStore()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	session := usecase.NewSessionService(store, log)
	instructor := usecase.NewInstructorService(store, nil, log)
	batches := usecase.NewBatchService(store, log)
	marketing := usecase.NewMarketingService(store, worker.NoopDispatcher{}, log)

	cfg := domain.DefaultRoundConfig()
	cfg.BatchSize = 1
	if _, err := store.InsertRoundConfig(ctx, 1, &cfg); err != nil {
		t.Fatal(err)
	}
	users := joinMany(t, session, []string{"JM1", "Mkt1", "JM2", "Mkt2"})
	if _, err := instructor.Assign(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	profile := testutil.ValidIdealProfile()
	if _, err := instructor.Config(ctx, 1, &cfg, profile); err != nil {
		t.Fatal(err)
	}
	if _, err := instructor.StartRound(ctx, 1); err != nil {
		t.Fatal(err)
	}
	jm := findJM(t, session, users)
	mkt := findMarketingOnTeam(t, session, users, *jm.TeamID)

	text := "1. Why did the boss cross the road? To get to the meeting.\n2. My manager said I was late. I said the meeting was early.\n3. The printer quit. It was out of paper and patience."
	batch, err := batches.Submit(ctx, jm.ID, 1, *jm.TeamID, []string{text}, "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := marketing.QueueNext(ctx, mkt.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	jokeID := item.Jokes[0].ID
	if _, err := marketing.Publish(ctx, mkt.ID, batch.ID, []ports.JokePublishDecision{
		{JokeID: jokeID, Title: "Office Week", IsPublished: true},
	}); err != nil {
		t.Fatal(err)
	}
	stub := llm.StubClassifier{
		Fixed:      map[int64]map[domain.Dimension]string{jokeID: cats(profile)},
		JokeCounts: map[int64]int{jokeID: jokeCount},
	}
	if err := usecase.NewClassificationService(store, stub, nil, "stub", log).ProcessBatch(ctx, batch.ID); err != nil {
		t.Fatal(err)
	}
	return store, jokeID
}

func TestSeveralJokesReleasedAsOneNeverSell(t *testing.T) {
	store, jokeID := classifyOneJoke(t, testutil.IdealLLMCats, 3)
	fit, err := store.GetJokeFit(context.Background(), jokeID)
	if err != nil {
		t.Fatal(err)
	}
	if fit.TrueFit != 0 || fit.JokeCount != 3 {
		t.Fatalf("fit %+v; want true_fit 0 and joke_count 3", fit)
	}
	// Its dimensions are still recorded, so the team's feedback can say how each read.
	if got := store.DimFits[jokeID][domain.DimTopic]; got != 1 {
		t.Fatalf("topic dim_fit = %v; want 1", got)
	}
	shelf, err := store.ListPublishedCandidates(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range shelf {
		if c.JokeID == jokeID {
			t.Fatal("several jokes in one are on the shelf; customers must never see them")
		}
	}
	// The team's feedback carries the count, so the screens can say why it did not sell.
	var found bool
	for _, b := range store.Batches {
		rows, err := store.ListTeamFeedbackJokes(context.Background(), 1, b.TeamID, 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.JokeID == jokeID {
				found = r.JokeCount == 3
			}
		}
	}
	if !found {
		t.Fatal("feedback row missing joke_count 3")
	}
}

func TestOneJokeWithTwoTopicsMatchesEither(t *testing.T) {
	twoTopics := func(p domain.IdealProfile) map[domain.Dimension]string {
		cats := testutil.IdealLLMCats(p)
		cats[domain.DimTopic] = "Animals|" + p[domain.DimTopic]
		return cats
	}
	store, jokeID := classifyOneJoke(t, twoTopics, 1)
	fit, err := store.GetJokeFit(context.Background(), jokeID)
	if err != nil {
		t.Fatal(err)
	}
	if fit.TrueFit != 6 || fit.JokeCount != 1 {
		t.Fatalf("fit %+v; want 6 of 6 as one joke", fit)
	}
	shelf, err := store.ListPublishedCandidates(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(shelf) != 1 || shelf[0].JokeID != jokeID {
		t.Fatalf("shelf %+v; want the joke for sale", shelf)
	}
}
