package ports

import (
	"context"

	"jokefactory/src/core/domain"
)

// JokeInput is one published joke handed to the LLM classifier.
// Length is classified in code and must not be returned by Classifier.
type JokeInput struct {
	JokeID int64
	Text   string
	Title  string
}

// JokeClassification is the LLM's reading of one joke: a category for each
// dimension but Length (Topic may hold two, see scoring.JoinTopics), and how
// many separate jokes the text holds.
type JokeClassification struct {
	JokeID     int64
	Categories map[domain.Dimension]string
	// JokeCount is how many separate jokes the text contains. More than one
	// means Marketing released several jokes as one; customers never buy it.
	// 0 (a classifier that does not count) is read as 1.
	JokeCount int
}

// Classifier classifies published jokes on every dimension but Length.
type Classifier interface {
	Classify(ctx context.Context, jokes []JokeInput) ([]JokeClassification, error)
}
