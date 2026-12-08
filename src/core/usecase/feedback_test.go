package usecase

import (
	"reflect"
	"testing"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
)

func TestSelectFeedbackDimensionsPreferImprove(t *testing.T) {
	fits := map[domain.Dimension]float64{}
	for _, dim := range scoring.AllDimensions {
		fits[dim] = 1.0
	}
	fits[domain.DimLength] = 0
	fits[domain.DimTopic] = 0
	fits[domain.DimHumorStyle] = 0
	fits[domain.DimComplexity] = 0

	good, improve := SelectFeedbackDimensions(fits, 0.75)
	wantImprove := []string{"LENGTH", "TOPIC"}
	wantGood := []string{"WORDPLAY"}
	if !reflect.DeepEqual(improve, wantImprove) {
		t.Fatalf("improve = %v, want %v", improve, wantImprove)
	}
	if !reflect.DeepEqual(good, wantGood) {
		t.Fatalf("good = %v, want %v", good, wantGood)
	}
}

func TestSelectFeedbackDimensionsNamesThreeOfSix(t *testing.T) {
	fits := map[domain.Dimension]float64{}
	for i, dim := range scoring.AllDimensions {
		fits[dim] = float64(i % 2)
	}
	good, improve := SelectFeedbackDimensions(fits, 0.75)
	if len(good)+len(improve) != 3 {
		t.Fatalf("good=%v improve=%v; want three dimensions in all", good, improve)
	}
}

func TestSelectFeedbackDimensionsBackfillPassWhenFewFails(t *testing.T) {
	fits := map[domain.Dimension]float64{}
	for _, dim := range scoring.AllDimensions {
		fits[dim] = 1.0
	}
	fits[domain.DimLength] = 0

	good, improve := SelectFeedbackDimensions(fits, 0.75)
	if !reflect.DeepEqual(improve, []string{"LENGTH"}) {
		t.Fatalf("improve = %v", improve)
	}
	wantGood := []string{"TOPIC", "HUMOR_STYLE"}
	if !reflect.DeepEqual(good, wantGood) {
		t.Fatalf("good = %v, want %v", good, wantGood)
	}
}

func TestSelectFeedbackDimensionsBackfillFailWhenFewPasses(t *testing.T) {
	fits := map[domain.Dimension]float64{}
	for _, dim := range scoring.AllDimensions {
		fits[dim] = 0
	}
	fits[domain.DimTitleFit] = 1.0
	fits[domain.DimWordplay] = 1.0

	good, improve := SelectFeedbackDimensions(fits, 0.75)
	if !reflect.DeepEqual(good, []string{"WORDPLAY"}) {
		t.Fatalf("good = %v", good)
	}
	wantImprove := []string{"LENGTH", "TOPIC"}
	if !reflect.DeepEqual(improve, wantImprove) {
		t.Fatalf("improve = %v, want %v", improve, wantImprove)
	}

	for _, dim := range scoring.AllDimensions {
		fits[dim] = 0
	}
	good, improve = SelectFeedbackDimensions(fits, 0.75)
	if len(good) != 0 || !reflect.DeepEqual(improve, []string{"LENGTH", "TOPIC", "HUMOR_STYLE"}) {
		t.Fatalf("nothing passes: good=%v improve=%v; want 3 to improve", good, improve)
	}
}

func TestSelectFeedbackDimensionsEmpty(t *testing.T) {
	good, improve := SelectFeedbackDimensions(nil, 0.75)
	if len(good) != 0 || len(improve) != 0 {
		t.Fatalf("got good=%v improve=%v", good, improve)
	}
}

func TestFeedbackStartVariesByJokeAndWraps(t *testing.T) {
	if FeedbackStart(0) != 0 || FeedbackStart(7) != 1 || FeedbackStart(12) != 0 || FeedbackStart(-1) != 5 {
		t.Fatalf("starts = %d %d %d %d", FeedbackStart(0), FeedbackStart(7), FeedbackStart(12), FeedbackStart(-1))
	}
}

func TestSelectFeedbackDimensionsFromShowsDifferentDimensionsPerJoke(t *testing.T) {
	// Jokes that miss the same dimensions must not all show the same card:
	// starting each joke at a different dimension surfaces later ones too.
	fits := map[domain.Dimension]float64{}
	for _, dim := range scoring.AllDimensions {
		fits[dim] = 0
	}
	fits[domain.DimLength] = 1
	fits[domain.DimWordplay] = 1
	fits[domain.DimTitleFit] = 1

	g0, i0 := SelectFeedbackDimensionsFrom(fits, 0.75, 0)
	g3, i3 := SelectFeedbackDimensionsFrom(fits, 0.75, 3)
	if !reflect.DeepEqual(i0, []string{"TOPIC", "HUMOR_STYLE"}) || !reflect.DeepEqual(g0, []string{"LENGTH"}) {
		t.Fatalf("start 0: good=%v improve=%v", g0, i0)
	}
	if !reflect.DeepEqual(i3, []string{"COMPLEXITY", "TOPIC"}) || !reflect.DeepEqual(g3, []string{"WORDPLAY"}) {
		t.Fatalf("start 3: good=%v improve=%v", g3, i3)
	}
	// Start 5 begins at Title Fit and wraps around to Length.
	g5, _ := SelectFeedbackDimensionsFrom(fits, 0.75, 5)
	if !reflect.DeepEqual(g5, []string{"TITLE_FIT"}) {
		t.Fatalf("start 5 good = %v", g5)
	}
}

func TestDirectionHint(t *testing.T) {
	cases := []struct {
		dim         domain.Dimension
		ideal, joke string
		want        string
	}{
		{domain.DimLength, "Short", "Long", HintLower},
		{domain.DimLength, "Long", "Medium", HintHigher},
		{domain.DimLength, "Medium", "Medium", ""},
		{domain.DimComplexity, "Simple", "Moderate", HintLower},
		{domain.DimWordplay, "None", "Medium", HintLower},
		{domain.DimTopic, "Work", "Food", ""},
		{domain.DimHumorStyle, "Pun", "Irony", ""},
		{domain.DimTitleFit, "", "Weak", ""},
		{domain.DimWordplay, "Heavy", "", ""},
		{domain.DimWordplay, "Heavy", "Not a category", ""},
	}
	for _, c := range cases {
		if got := DirectionHint(c.dim, c.ideal, c.joke); got != c.want {
			t.Errorf("DirectionHint(%s, %q, %q) = %q, want %q", c.dim, c.ideal, c.joke, got, c.want)
		}
	}
}
