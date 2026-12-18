package usecase_test

import (
	"context"
	"log/slog"
	"os"
	"reflect"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
	"jokefactory/src/core/ports"
	"jokefactory/src/core/usecase"
	"jokefactory/src/core/usecase/testutil"
	"jokefactory/src/infra/worker"
)

func TestFeedbackService(t *testing.T) {
	ctx := context.Background()
	store := testutil.NewStore()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))

	session := usecase.NewSessionService(store, log)
	instructor := usecase.NewInstructorService(store, nil, log)
	batches := usecase.NewBatchService(store, log)
	marketing := usecase.NewMarketingService(store, worker.NoopDispatcher{}, log)
	feedback := usecase.NewFeedbackService(store, log)

	defaults := domain.DefaultRoundConfig()
	defaults.BatchSize = 1
	defaults.FeedbackJokeCount = 2
	defaults.FeedbackPassThreshold = 0.75
	if _, err := store.InsertRoundConfig(ctx, 1, &defaults); err != nil {
		t.Fatal(err)
	}
	users := joinMany(t, session, []string{"JM1", "Mkt1", "JM2", "Mkt2"})
	if _, err := instructor.Assign(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	cfg := defaults
	if _, err := instructor.Config(ctx, 1, &cfg, testutil.ValidIdealProfile()); err != nil {
		t.Fatal(err)
	}
	if _, err := instructor.StartRound(ctx, 1); err != nil {
		t.Fatal(err)
	}

	jm := findJM(t, session, users)
	mkt := findMarketingOnTeam(t, session, users, *jm.TeamID)

	cats := map[domain.Dimension]string{}
	publishAndFit := func(title string, dimFits map[domain.Dimension]float64, bought bool) int64 {
		t.Helper()
		batch, err := batches.Submit(ctx, jm.ID, 1, *jm.TeamID, []string{"a short joke text"}, "")
		if err != nil {
			t.Fatal(err)
		}
		item, err := marketing.QueueNext(ctx, mkt.ID, 1)
		if err != nil {
			t.Fatal(err)
		}
		jokeID := item.Jokes[0].ID
		if _, err := marketing.Publish(ctx, mkt.ID, batch.ID, []ports.JokePublishDecision{
			{JokeID: jokeID, Title: title, IsPublished: true},
		}); err != nil {
			t.Fatal(err)
		}
		if err := store.PersistJokeFits(ctx, []ports.JokeFitMaterialization{{
			JokeID: jokeID, RoundID: 1, Categories: cats,
			DimFits: dimFits, TrueFit: 5,
		}}); err != nil {
			t.Fatal(err)
		}
		if bought {
			custID := store.NextAICust
			store.NextAICust++
			store.AICustomers[custID] = &domain.AICustomer{
				ID: custID, RoundID: 1, PersonalThreshold: 1,
				StartingBudget: 3, RemainingBudget: 2, CreatedAt: time.Now().UTC(),
			}
			if err := store.BuyJoke(ctx, 1, custID, jokeID, *jm.TeamID, 1, 0); err != nil {
				t.Fatal(err)
			}
		}
		return jokeID
	}

	allFail := map[domain.Dimension]float64{}
	mixed := map[domain.Dimension]float64{}
	for _, dim := range scoring.AllDimensions {
		allFail[dim] = 0.0
		mixed[dim] = 1.0
	}
	mixed[domain.DimLength] = 0
	mixed[domain.DimTopic] = 0
	mixed[domain.DimComplexity] = 0

	olderID := publishAndFit("Older Joke", mixed, false)
	time.Sleep(2 * time.Millisecond)
	// The joke that sells is classified on the ideal everywhere, so it shows its
	// levels but no direction hints.
	cats = map[domain.Dimension]string{
		domain.DimLength: "Medium", domain.DimTopic: "Animals|Work", domain.DimHumorStyle: "Observational",
		domain.DimComplexity: "Moderate", domain.DimWordplay: "Medium", domain.DimTitleFit: "Strong",
	}
	newerID := publishAndFit("Corporate Comedy", mixed, true)
	time.Sleep(2 * time.Millisecond)
	// The newest joke misses everything and is classified off the ideal on every
	// ordered scale, so each ordinal dimension it shows carries a direction.
	cats = map[domain.Dimension]string{
		domain.DimLength: "Long", domain.DimTopic: "Food", domain.DimHumorStyle: "Pun", domain.DimComplexity: "Expert",
		domain.DimWordplay: "None", domain.DimTitleFit: "Weak",
	}
	newestID := publishAndFit("Newest", allFail, false)

	items, err := feedback.Get(ctx, 1, *jm.TeamID, mkt.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Every released joke, newest first: feedback_joke_count no longer caps it.
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want all 3 released jokes", len(items))
	}
	if items[0].JokeID != newestID || items[1].JokeID != newerID || items[2].JokeID != olderID {
		t.Fatalf("order = [%d,%d,%d], want [%d,%d,%d]",
			items[0].JokeID, items[1].JokeID, items[2].JokeID, newestID, newerID, olderID)
	}
	if !items[1].WasBought || items[1].SoldCount != 1 {
		t.Fatalf("Corporate Comedy: was_bought %v sold %d, want true and 1", items[1].WasBought, items[1].SoldCount)
	}
	// Every released joke shows its dimensions, sold or not: all six, in
	// rubric order, each with its level and whether it landed.
	if len(items[0].Dimensions) != 6 {
		t.Fatalf("unsold newest joke dimensions = %+v, want all six", items[0].Dimensions)
	}
	for _, d := range items[0].Dimensions {
		if d.Landed || d.Category == "" {
			t.Fatalf("the newest joke misses everything and shows each level: %+v", items[0].Dimensions)
		}
	}
	wantDims := []usecase.DimensionResult{
		{Dimension: "LENGTH", Category: "Medium", Landed: false},
		{Dimension: "TOPIC", Category: "Animals|Work", Landed: false},
		{Dimension: "HUMOR_STYLE", Category: "Observational", Landed: true},
		{Dimension: "COMPLEXITY", Category: "Moderate", Landed: false},
		{Dimension: "WORDPLAY", Category: "Medium", Landed: true},
		{Dimension: "TITLE_FIT", Category: "Strong", Landed: true},
	}
	if !reflect.DeepEqual(items[1].Dimensions, wantDims) {
		t.Fatalf("sold joke dimensions = %+v, want %+v", items[1].Dimensions, wantDims)
	}
	// Each joke walks the dimensions from its own starting point (jokeID mod the dimension count).
	wantGood, wantImprove := usecase.SelectFeedbackDimensionsFrom(mixed, 0.75, usecase.FeedbackStart(newerID))
	if !reflect.DeepEqual(items[1].ImproveDimensions, wantImprove) || !reflect.DeepEqual(items[1].GoodDimensions, wantGood) {
		t.Fatalf("mixed good=%v improve=%v, want good=%v improve=%v",
			items[1].GoodDimensions, items[1].ImproveDimensions, wantGood, wantImprove)
	}
	failed := map[string]bool{"LENGTH": true, "TOPIC": true, "COMPLEXITY": true}
	if len(items[1].ImproveDimensions) != 2 || len(items[1].GoodDimensions) != 1 {
		t.Fatalf("mixed wants 2 improve + 1 good, got %v / %v", items[1].ImproveDimensions, items[1].GoodDimensions)
	}
	for _, d := range items[1].ImproveDimensions {
		if !failed[d] {
			t.Fatalf("improve %s is not a failed dimension", d)
		}
	}
	for _, d := range items[1].GoodDimensions {
		if failed[d] {
			t.Fatalf("good %s is a failed dimension", d)
		}
	}
	// Its categories sit on the ideal, so it carries no direction hints.
	if len(items[1].ImproveHints) != 0 {
		t.Fatalf("hints on the ideal: %v", items[1].ImproveHints)
	}
	wantHint := map[string]string{
		"LENGTH": usecase.HintLower, "COMPLEXITY": usecase.HintLower, "WORDPLAY": usecase.HintHigher,
	}
	if len(items[0].ImproveDimensions) == 0 {
		t.Fatal("newest joke has no improve dimensions")
	}
	for _, d := range items[0].ImproveDimensions {
		if got := items[0].ImproveHints[d]; got != wantHint[d] {
			t.Fatalf("hint for %s = %q, want %q (hints %v)", d, got, wantHint[d], items[0].ImproveHints)
		}
	}

	// A customer returns the joke that sold. It no longer has a buyer, but it
	// sold once, so it keeps its sale count and its six levels.
	for id, p := range store.Purchases {
		if p.JokeID == newerID {
			delete(store.Purchases, id)
		}
	}
	items, err = feedback.Get(ctx, 1, *jm.TeamID, mkt.ID)
	if err != nil {
		t.Fatal(err)
	}
	if items[1].WasBought || items[1].SoldCount != 1 || len(items[1].Dimensions) != 6 {
		t.Fatalf("returned joke: was_bought %v sold %d dims %d, want false, 1, 6",
			items[1].WasBought, items[1].SoldCount, len(items[1].Dimensions))
	}

	if _, err := feedback.Get(ctx, 1, *jm.TeamID, jm.ID); err != nil {
		t.Fatalf("JM feedback: %v", err)
	}

	otherMkt := findOtherTeamMarketing(t, session, users, *jm.TeamID)
	if _, err := feedback.Get(ctx, 1, *jm.TeamID, otherMkt.ID); err == nil {
		t.Fatal("expected forbidden for other team")
	}
}
