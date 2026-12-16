package scoring

import (
	"slices"

	"jokefactory/src/core/domain"
)

// Customers differ in one thing: the topic they want. A round's ideal Topic
// holds three topics, most wanted first ("Work|Animals|Food", joined like a
// joke's own two), and each customer wants one of them. Every other criterion
// of the ideal is the same for all customers.

// TopicShares is how many of every ten customers want each of the ideal's
// topics, in order: 50 %, 30 % and 20 %.
var TopicShares = []int{5, 3, 2}

// customersPerCycle is what TopicShares adds up to.
const customersPerCycle = 10

// topicOrder deals TopicShares out over ten customers in a row, spread so no
// topic's customers bunch up.
var topicOrder = [customersPerCycle]int{0, 1, 0, 2, 0, 1, 0, 1, 0, 2}

// IdealTopics returns the topics of an ideal Topic, most wanted first.
func IdealTopics(ideal string) []string { return SplitTopics(ideal) }

// CustomerTopic is the topic customer n (1, 2, …) of a round wants. It depends
// only on n, so every ten customers split exactly by TopicShares and callers
// racing to create the same customer agree. It is "" when the ideal does not
// hold three topics: then every customer wants what the ideal says.
func CustomerTopic(ideal string, n int) string {
	topics := IdealTopics(ideal)
	if len(topics) != len(TopicShares) || n < 1 {
		return ""
	}
	return topics[topicOrder[(n-1)%customersPerCycle]]
}

// FitFor is a joke's fit for one customer. trueFit counts the topic point
// (topicFit) when the joke is about any of the ideal's topics; a customer who
// wants another topic than the joke's does not give that point.
func FitFor(trueFit, topicFit float64, jokeTopics, customerTopic string) float64 {
	if customerTopic == "" || slices.Contains(SplitTopics(jokeTopics), customerTopic) {
		return trueFit
	}
	return trueFit - topicFit
}

// IsValidIdeal reports whether category may be the ideal on dim: one allowed
// category, or for Topic three distinct topics, most wanted first. One topic
// alone is also accepted and means every customer wants it: rounds stored
// before customers differed, and pages built before then, hold one.
func IsValidIdeal(dim domain.Dimension, category string) bool {
	if dim != domain.DimTopic {
		return IsValidCategory(dim, category)
	}
	topics := IdealTopics(category)
	if len(topics) != 1 && len(topics) != len(TopicShares) {
		return false
	}
	for i, t := range topics {
		if !IsValidCategory(dim, t) || slices.Contains(topics[:i], t) {
			return false
		}
	}
	return true
}
