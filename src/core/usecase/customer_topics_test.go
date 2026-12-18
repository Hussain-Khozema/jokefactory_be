package usecase

import (
	"context"
	"log/slog"
	"math/rand"
	"reflect"
	"sort"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
	"jokefactory/src/core/usecase/testutil"
)

const threeTopics = "Work|Animals|Food"

// topicRound is a steady round whose customers want wanted, with leanRound's
// two jokes graded on Topic: hi is about hiTopics (one point, part of its
// fit), lo about none of the wanted topics.
func topicRound(t *testing.T, st *testutil.Store, wanted, hiTopics string, hiFit float64) (round *domain.Round, hi int64) {
	t.Helper()
	round = steadyRound(t, st, 5) // 10 a minute
	round.MaxSalesPerJoke = 0     // every buyer counts
	st.Rounds[round.ID] = round
	const lo int64 = 201
	hi = 101
	st.Ideals[round.ID] = domain.IdealProfile{domain.DimTopic: wanted}
	st.JokeFits[hi] = &domain.JokeFit{JokeID: hi, RoundID: round.ID, TrueFit: hiFit}
	st.DimValues[hi] = map[domain.Dimension]string{domain.DimTopic: hiTopics}
	st.DimFits[hi] = map[domain.Dimension]float64{domain.DimTopic: 1}
	st.DimValues[lo] = map[domain.Dimension]string{domain.DimTopic: "Travel"}
	st.DimFits[lo] = map[domain.Dimension]float64{domain.DimTopic: 0}
	return round, hi
}

func serveFor(t *testing.T, st *testutil.Store, round *domain.Round, d time.Duration) {
	t.Helper()
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	if err := svc.ServeArrivals(context.Background(), round.ID, round.StartedAt.Add(d)); err != nil {
		t.Fatal(err)
	}
}

func customersByTopic(t *testing.T, st *testutil.Store, roundID int64) map[string]int {
	out := map[string]int{}
	for _, c := range mustList(t, st, roundID) {
		out[c.Topic]++
	}
	return out
}

// buyersByTopic counts the customers who bought the joke, by the topic they want.
func buyersByTopic(st *testutil.Store, jokeID int64) map[string]int {
	out := map[string]int{}
	for _, p := range st.Purchases {
		if p.JokeID == jokeID {
			out[st.AICustomers[p.AICustomerID].Topic]++
		}
	}
	return out
}

func TestCustomersSplitByTopic(t *testing.T) {
	st := testutil.NewStore()
	round, _ := topicRound(t, st, threeTopics, "Work", 4.5)
	for _, d := range []time.Duration{3 * time.Minute, 10 * time.Minute, 10 * time.Minute} {
		serveFor(t, st, round, d)
	}
	want := map[string]int{"Work": 50, "Animals": 30, "Food": 20}
	if got := customersByTopic(t, st, round.ID); !reflect.DeepEqual(got, want) {
		t.Fatalf("100 customers split %v; want %v", got, want)
	}
}

// A joke that needs its topic point sells only to the customers who want that
// topic; one that clears the bar without it sells to everyone.
func TestAJokeSellsToTheCustomersWhoWantItsTopic(t *testing.T) {
	for _, c := range []struct {
		name, wanted, joke string
		fit                float64
		want               map[string]int
	}{
		{"one topic", threeTopics, "Work", 4, map[string]int{"Work": 50}},
		{"third topic", threeTopics, "Food", 4, map[string]int{"Food": 20}},
		{"two of the topics", threeTopics, "Animals|Work", 4, map[string]int{"Work": 50, "Animals": 30}},
		{"clears the bar without its topic", threeTopics, "Work", 4.5, map[string]int{"Work": 50, "Animals": 30, "Food": 20}},
		{"a round with one topic", "Work", "Work", 4, map[string]int{"": 100}},
	} {
		st := testutil.NewStore()
		round, hi := topicRound(t, st, c.wanted, c.joke, c.fit) // the threshold is 3.5
		serveFor(t, st, round, 10*time.Minute)
		if got := buyersByTopic(st, hi); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: buyers %v; want %v", c.name, got, c.want)
		}
	}
}

// The window mode creates everyone at the start, with the same shares; a
// CLASSIC round's customers do not differ.
func TestCustomersGeneratedAtStartSplitByTopic(t *testing.T) {
	st := testutil.NewStore()
	round, _, _ := leanRound(t, st) // 10 customers
	st.Ideals[round.ID] = domain.IdealProfile{domain.DimTopic: threeTopics}
	svc := NewAICustomerService(st, rand.New(rand.NewSource(1)), slog.Default())
	if err := svc.GenerateCustomers(context.Background(), round); err != nil {
		t.Fatal(err)
	}
	if got, want := customersByTopic(t, st, round.ID), (map[string]int{"Work": 5, "Animals": 3, "Food": 2}); !reflect.DeepEqual(got, want) {
		t.Fatalf("customers split %v; want %v", got, want)
	}
	classic := *round
	classic.MarketMode = domain.MarketClassic
	if err := svc.GenerateCustomers(context.Background(), &classic); err != nil {
		t.Fatal(err)
	}
	if got, want := customersByTopic(t, st, round.ID), (map[string]int{"": 10}); !reflect.DeepEqual(got, want) {
		t.Fatalf("classic customers split %v; want %v", got, want)
	}
}

func TestBuildTopicDemand(t *testing.T) {
	got := buildTopicDemand(1, []string{"Work", "Animals", "Food"}, &ports.TopicCounts{
		Customers: map[string]int{"Work": 50, "Animals": 30, "Food": 20},
		Jokes:     map[string]int{"Work": 4, "Food|Animals": 3, "Travel": 2},
		Sales: []ports.TopicSales{
			{JokeTopics: "Work", CustomerTopic: "Work", Count: 10},
			{JokeTopics: "Food|Animals", CustomerTopic: "Food", Count: 5}, // the buyer's topic
			{JokeTopics: "Food|Animals", CustomerTopic: "Work", Count: 3}, // neither: the most wanted one it is about
			{JokeTopics: "Travel", CustomerTopic: "Animals", Count: 2},
		},
	})
	want := &TopicDemand{
		RoundID: 1, Customers: 100, Sales: 20,
		Topics: []TopicDemandRow{
			{Topic: "Work", Share: 50, Customers: 50, Jokes: 4, Sales: 10},
			{Topic: "Animals", Share: 30, Customers: 30, Jokes: 3, Sales: 3},
			{Topic: "Food", Share: 20, Customers: 20, Jokes: 3, Sales: 5},
		},
		Other: TopicDemandOther{Jokes: 2, Sales: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("demand %+v; want %+v", got, want)
	}

	one := buildTopicDemand(1, []string{"Work"}, &ports.TopicCounts{Customers: map[string]int{"": 12}})
	if len(one.Topics) != 1 || one.Topics[0].Share != 100 || one.Topics[0].Customers != 12 {
		t.Fatalf("a round with one topic: %+v; want all 12 customers on it", one)
	}
}

func TestExampleAimsAtTheMostWantedTopic(t *testing.T) {
	profile := domain.IdealProfile{domain.DimTopic: threeTopics, domain.DimLength: "Short"}
	got := mostWanted(profile)
	if got[domain.DimTopic] != "Work" || got[domain.DimLength] != "Short" {
		t.Fatalf("mostWanted = %v", got)
	}
	keys := make([]string, 0, len(profile))
	for _, v := range profile {
		keys = append(keys, v)
	}
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, []string{"Short", threeTopics}) {
		t.Fatalf("the round's own profile changed: %v", profile)
	}
}
