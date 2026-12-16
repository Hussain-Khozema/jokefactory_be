package scoring

import (
	"testing"

	"jokefactory/src/core/domain"
)

const threeTopics = "Work|Animals|Food"

func TestCustomerTopicSharesPerTen(t *testing.T) {
	t.Parallel()
	for start := 1; start <= 91; start += 10 {
		got := map[string]int{}
		for n := start; n < start+10; n++ {
			got[CustomerTopic(threeTopics, n)]++
		}
		if got["Work"] != 5 || got["Animals"] != 3 || got["Food"] != 2 {
			t.Fatalf("customers from %d split %v; want 5, 3 and 2", start, got)
		}
	}
	sum := 0
	for _, s := range TopicShares {
		sum += s
	}
	if sum != customersPerCycle {
		t.Fatalf("TopicShares add up to %d; want %d", sum, customersPerCycle)
	}
	for _, ideal := range []string{"Work", ""} {
		if got := CustomerTopic(ideal, 1); got != "" {
			t.Errorf("ideal %q gives customer 1 the topic %q; want none of their own", ideal, got)
		}
	}
}

func TestFitFor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name              string
		trueFit, topicFit float64
		joke, wants       string
		want              float64
	}{
		{"the customer's topic", 4.5, 1, "Work", "Work", 4.5},
		{"another customer's topic", 4.5, 1, "Work", "Food", 3.5},
		{"second of the joke's two topics", 4.5, 1, "Animals|Work", "Work", 4.5},
		{"customers with no topic of their own", 4.5, 1, "Work", "", 4.5},
		{"a joke on no wanted topic", 4, 0, "Travel", "Work", 4},
	} {
		if got := FitFor(c.trueFit, c.topicFit, c.joke, c.wants); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDimFitIdealWithThreeTopics(t *testing.T) {
	t.Parallel()
	for joke, want := range map[string]float64{
		"Work": 1, "Animals": 1, "Food": 1, "Travel|Food": 1, "Travel": 0, "": 0,
	} {
		if got := DimFit(domain.DimTopic, threeTopics, joke); got != want {
			t.Errorf("DimFit(Topic, %q, %q) = %v, want %v", threeTopics, joke, got, want)
		}
	}
}

func TestIsValidIdealTopics(t *testing.T) {
	t.Parallel()
	for ideal, want := range map[string]bool{
		threeTopics:                true,
		"Work":                     true, // stored before customers differed
		"Work|Animals":             false,
		"Work|Animals|Food|Travel": false,
		"Work|Animals|Work":        false,
		"Work|Animals|Office":      false,
		"Work|Animals|":            false,
		"":                         false,
	} {
		if got := IsValidIdeal(domain.DimTopic, ideal); got != want {
			t.Errorf("IsValidIdeal(Topic, %q) = %v, want %v", ideal, got, want)
		}
	}
	if IsValidIdeal(domain.DimHumorStyle, "Pun|Irony|Absurdity") {
		t.Error("only Topic may hold three")
	}
}
