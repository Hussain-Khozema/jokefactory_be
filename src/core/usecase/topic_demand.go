package usecase

import (
	"context"
	"slices"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
	"jokefactory/src/core/ports"
)

// TopicDemand compares, for one round, what customers wanted with what teams
// published and sold. Instructor only: it names the hidden topics.
type TopicDemand struct {
	RoundID int64 `json:"round_id"`
	// Customers is everyone who has shopped; Sales every joke they bought.
	Customers int `json:"customers"`
	Sales     int `json:"sales"`
	// Topics are the round's wanted topics, most wanted first.
	Topics []TopicDemandRow `json:"topics"`
	// Other is the published jokes about none of them, and their sales.
	Other TopicDemandOther `json:"other"`
}

// TopicDemandRow is one wanted topic. A published joke about two wanted topics
// counts in both rows' Jokes; each sale counts once.
type TopicDemandRow struct {
	Topic     string `json:"topic"`
	Share     int    `json:"share"` // percent of customers who want it
	Customers int    `json:"customers"`
	Jokes     int    `json:"jokes"`
	Sales     int    `json:"sales"`
}

type TopicDemandOther struct {
	Jokes int `json:"jokes"`
	Sales int `json:"sales"`
}

// TopicDemand reads a round's demand by topic.
func (s *InstructorService) TopicDemand(ctx context.Context, roundID int64) (*TopicDemand, error) {
	if _, err := s.repo.GetRoundByID(ctx, roundID); err != nil {
		return nil, err
	}
	profile, err := s.repo.GetIdealProfile(ctx, roundID)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.TopicCounts(ctx, roundID)
	if err != nil {
		return nil, err
	}
	return buildTopicDemand(roundID, scoring.IdealTopics(profile[domain.DimTopic]), counts), nil
}

// buildTopicDemand sums the counts per wanted topic. A sale goes to the
// buyer's topic when the joke is about it, else to the first wanted topic the
// joke is about, else to Other, so the sales always add up to the total.
func buildTopicDemand(roundID int64, wanted []string, counts *ports.TopicCounts) *TopicDemand {
	out := &TopicDemand{RoundID: roundID, Topics: make([]TopicDemandRow, len(wanted))}
	for i, t := range wanted {
		share := 100
		if len(wanted) == len(scoring.TopicShares) {
			share = scoring.TopicShares[i] * 10
		}
		out.Topics[i] = TopicDemandRow{Topic: t, Share: share}
	}
	for topic, n := range counts.Customers {
		out.Customers += n
		if i := slices.Index(wanted, topic); i >= 0 {
			out.Topics[i].Customers += n
		} else if topic == "" && len(wanted) == 1 {
			out.Topics[0].Customers += n // everyone wants the one topic
		}
	}
	for topics, n := range counts.Jokes {
		about := scoring.SplitTopics(topics)
		hit := false
		for i, t := range wanted {
			if slices.Contains(about, t) {
				out.Topics[i].Jokes += n
				hit = true
			}
		}
		if !hit {
			out.Other.Jokes += n
		}
	}
	for _, sale := range counts.Sales {
		out.Sales += sale.Count
		if i := saleTopic(wanted, sale); i >= 0 {
			out.Topics[i].Sales += sale.Count
		} else {
			out.Other.Sales += sale.Count
		}
	}
	return out
}

// saleTopic is the index of the wanted topic a sale counts for, or -1.
func saleTopic(wanted []string, sale ports.TopicSales) int {
	about := scoring.SplitTopics(sale.JokeTopics)
	if i := slices.Index(wanted, sale.CustomerTopic); i >= 0 && slices.Contains(about, sale.CustomerTopic) {
		return i
	}
	return slices.IndexFunc(wanted, func(t string) bool { return slices.Contains(about, t) })
}
