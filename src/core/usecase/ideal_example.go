package usecase

import (
	"context"
	"log/slog"
	"maps"
	"sync"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
	"jokefactory/src/core/ports"
)

// Ideal example status values, as the instructor screen reads them.
const (
	IdealExampleWriting = "WRITING"
	IdealExampleReady   = "READY"
	IdealExampleFailed  = "FAILED"
)

// IdealExample is an AI-written joke aimed at a round's ideal profile, graded
// by the same classifier that grades the class, so the instructor sees what
// they set and how close the grader thinks it is (TrueFit, 0–12).
type IdealExample struct {
	Status  string
	Title   string
	Text    string
	TrueFit float64
}

// idealExampleAttempts is how many drafts are written at most; the best-graded one is kept.
const idealExampleAttempts = 2

// idealExampleTimeout bounds one round's whole write-and-grade (the reasoning model takes 30–60 s a call).
const idealExampleTimeout = 4 * time.Minute

// IdealExampleService writes one example per started round, in the background.
//
// Examples live in memory, keyed by round and start time: no migration, a
// Reset Game (new start time) never shows a stale example, and after a
// restart the next read simply writes it again.
type IdealExampleService struct {
	writer     ports.IdealJokeWriter
	classifier ports.Classifier
	log        *slog.Logger

	mu       sync.Mutex
	examples map[idealExampleKey]*IdealExample
}

type idealExampleKey struct {
	roundID   int64
	startedAt int64
}

// NewIdealExampleService returns nil when there is no writer (local pilots), and every method is nil-safe.
func NewIdealExampleService(writer ports.IdealJokeWriter, classifier ports.Classifier, log *slog.Logger) *IdealExampleService {
	if writer == nil || classifier == nil {
		return nil
	}
	return &IdealExampleService{writer: writer, classifier: classifier, log: log, examples: map[idealExampleKey]*IdealExample{}}
}

func keyOf(round *domain.Round) (idealExampleKey, bool) {
	if round == nil || round.StartedAt == nil {
		return idealExampleKey{}, false
	}
	return idealExampleKey{roundID: round.ID, startedAt: round.StartedAt.UnixNano()}, true
}

// Ensure starts writing the example for a started round unless one exists or is being written.
// Practice gets none: no screen shows its customer.
func (s *IdealExampleService) Ensure(round *domain.Round, profile domain.IdealProfile) {
	if s == nil || (round != nil && round.IsPractice) {
		return
	}
	key, ok := keyOf(round)
	if !ok || len(profile) == 0 {
		return
	}
	s.mu.Lock()
	if _, exists := s.examples[key]; exists {
		s.mu.Unlock()
		return
	}
	entry := &IdealExample{Status: IdealExampleWriting}
	s.examples[key] = entry
	s.mu.Unlock()

	go s.write(key, mostWanted(profile))
}

// mostWanted is the profile of the round's biggest group of customers: the
// example is one joke, so it aims at the most wanted topic alone.
func mostWanted(profile domain.IdealProfile) domain.IdealProfile {
	out := maps.Clone(profile)
	if topics := scoring.IdealTopics(profile[domain.DimTopic]); len(topics) > 0 {
		out[domain.DimTopic] = topics[0]
	}
	return out
}

// Get returns a copy of the round's example, or nil when there is none.
func (s *IdealExampleService) Get(round *domain.Round) *IdealExample {
	if s == nil {
		return nil
	}
	key, ok := keyOf(round)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ex, ok := s.examples[key]; ok {
		c := *ex
		return &c
	}
	return nil
}

func (s *IdealExampleService) write(key idealExampleKey, profile domain.IdealProfile) {
	ctx, cancel := context.WithTimeout(context.Background(), idealExampleTimeout)
	defer cancel()

	var best *IdealExample
	for attempt := 0; attempt < idealExampleAttempts; attempt++ {
		ex, err := s.writeOnce(ctx, profile)
		if err != nil {
			s.log.Warn("ideal example draft failed", "round_id", key.roundID, "attempt", attempt+1, "error", err)
			continue
		}
		if best == nil || ex.TrueFit > best.TrueFit {
			best = ex
		}
		if best.TrueFit >= float64(len(scoring.AllDimensions))-1 {
			break // within a point of a perfect 12: good enough
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if best == nil {
		s.examples[key] = &IdealExample{Status: IdealExampleFailed}
		return
	}
	best.Status = IdealExampleReady
	s.examples[key] = best
	s.log.Info("ideal example written", "round_id", key.roundID, "true_fit", best.TrueFit)
}

// writeOnce writes one draft and grades it exactly as a class joke is graded.
func (s *IdealExampleService) writeOnce(ctx context.Context, profile domain.IdealProfile) (*IdealExample, error) {
	draft, err := s.writer.WriteIdealJoke(ctx, profile)
	if err != nil {
		return nil, err
	}
	joke := domain.Joke{ID: 1, Text: draft.Text, Title: &draft.Title}
	results, err := s.classifier.Classify(ctx, []ports.JokeInput{{JokeID: joke.ID, Text: draft.Text, Title: draft.Title}})
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]ports.JokeClassification, len(results))
	for _, r := range results {
		byID[r.JokeID] = r
	}
	fit, err := materializeJokeFit(&joke, 0, byID, scoring.IdealProfile(profile))
	if err != nil {
		return nil, err
	}
	return &IdealExample{Title: draft.Title, Text: draft.Text, TrueFit: fit.TrueFit}, nil
}
