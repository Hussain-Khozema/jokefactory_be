package usecase_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
	"jokefactory/src/core/ports"
	"jokefactory/src/core/usecase"
)

// A profile every dimension of which the fake classifier can match or miss.
func exampleProfile() domain.IdealProfile {
	p := domain.IdealProfile{}
	for _, dim := range scoring.AllDimensions {
		if dim == domain.DimTitleFit {
			continue
		}
		p[dim] = scoring.Specs[dim].Categories[0]
	}
	p[domain.DimLength] = scoring.LengthShort
	return p
}

type fakeWriter struct {
	mu    sync.Mutex
	texts []string // one per call; an empty entry fails that call
	calls int
}

func (w *fakeWriter) WriteIdealJoke(context.Context, domain.IdealProfile) (ports.IdealJokeDraft, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	i := w.calls
	w.calls++
	if i >= len(w.texts) || w.texts[i] == "" {
		return ports.IdealJokeDraft{}, errors.New("writer down")
	}
	return ports.IdealJokeDraft{Title: "T", Text: w.texts[i]}, nil
}

// fakeGrader matches the profile on every LLM dimension for "perfect", and
// misses Topic and Complexity (two points) for anything else.
type fakeGrader struct{ profile domain.IdealProfile }

func (g fakeGrader) Classify(_ context.Context, jokes []ports.JokeInput) ([]ports.JokeClassification, error) {
	out := make([]ports.JokeClassification, 0, len(jokes))
	for _, j := range jokes {
		cats := map[domain.Dimension]string{}
		for _, dim := range scoring.LLMDimensions() {
			if dim == domain.DimTitleFit {
				cats[dim] = "Perfect"
				continue
			}
			cats[dim] = g.profile[dim]
		}
		if j.Text != "perfect" {
			cats[domain.DimTopic] = scoring.Specs[domain.DimTopic].Categories[1]
			cats[domain.DimComplexity] = farCategory(domain.DimComplexity, g.profile[domain.DimComplexity])
		}
		out = append(out, ports.JokeClassification{JokeID: j.JokeID, Categories: cats})
	}
	return out, nil
}

// farCategory is a category of dim at least two steps from ideal, so it scores 0.
func farCategory(dim domain.Dimension, ideal string) string {
	cats := scoring.Specs[dim].Categories
	i := scoring.CategoryIndex(dim, ideal)
	if i < len(cats)/2 {
		return cats[len(cats)-1]
	}
	return cats[0]
}

func startedRound(id int64) *domain.Round {
	t := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	return &domain.Round{ID: id, StartedAt: &t}
}

func waitReady(t *testing.T, svc *usecase.IdealExampleService, r *domain.Round) *usecase.IdealExample {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ex := svc.Get(r); ex != nil && ex.Status != usecase.IdealExampleWriting {
			return ex
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("example never finished")
	return nil
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestIdealExample_WritesGradesAndKeepsTheBetterDraft(t *testing.T) {
	p := exampleProfile()
	w := &fakeWriter{texts: []string{"close", "perfect"}}
	svc := usecase.NewIdealExampleService(w, fakeGrader{p}, quiet)
	r := startedRound(1)

	svc.Ensure(r, p)
	if got := svc.Get(r); got == nil || got.Status != usecase.IdealExampleWriting {
		t.Fatalf("right after Ensure: want WRITING, got %+v", got)
	}
	ex := waitReady(t, svc, r)
	if ex.Status != usecase.IdealExampleReady || ex.Text != "perfect" || ex.TrueFit != 6 {
		t.Fatalf("want the perfect draft at 6, got %+v", ex)
	}
	if w.calls != 2 {
		t.Fatalf("want 2 drafts, got %d", w.calls)
	}
}

func TestIdealExample_StopsAfterAGoodFirstDraft(t *testing.T) {
	p := exampleProfile()
	w := &fakeWriter{texts: []string{"perfect", "perfect"}}
	svc := usecase.NewIdealExampleService(w, fakeGrader{p}, quiet)
	r := startedRound(1)
	svc.Ensure(r, p)
	waitReady(t, svc, r)
	if w.calls != 1 {
		t.Fatalf("a 6/6 first draft needs no second: %d calls", w.calls)
	}
}

func TestIdealExample_FailsWhenEveryDraftFails(t *testing.T) {
	p := exampleProfile()
	svc := usecase.NewIdealExampleService(&fakeWriter{}, fakeGrader{p}, quiet)
	r := startedRound(1)
	svc.Ensure(r, p)
	if ex := waitReady(t, svc, r); ex.Status != usecase.IdealExampleFailed {
		t.Fatalf("want FAILED, got %+v", ex)
	}
}

func TestIdealExample_OncePerStartAndNoneBeforeStart(t *testing.T) {
	p := exampleProfile()
	w := &fakeWriter{texts: []string{"perfect", "perfect", "perfect"}}
	svc := usecase.NewIdealExampleService(w, fakeGrader{p}, quiet)
	r := startedRound(1)
	svc.Ensure(r, p)
	waitReady(t, svc, r)
	svc.Ensure(r, p) // a second read of the same start writes nothing new
	if w.calls != 1 {
		t.Fatalf("want one draft per start, got %d", w.calls)
	}

	restarted := startedRound(1)
	later := restarted.StartedAt.Add(time.Hour)
	restarted.StartedAt = &later // Reset Game, then a new start
	if svc.Get(restarted) != nil {
		t.Fatal("an example from an earlier start must not show")
	}

	svc.Ensure(&domain.Round{ID: 2}, p) // not started
	if svc.Get(&domain.Round{ID: 2}) != nil {
		t.Fatal("an unstarted round has no example")
	}
}

func TestIdealExample_OffIsNilSafe(t *testing.T) {
	var svc *usecase.IdealExampleService = usecase.NewIdealExampleService(nil, nil, quiet)
	if svc != nil {
		t.Fatal("no writer means no service")
	}
	svc.Ensure(startedRound(1), exampleProfile())
	if svc.Get(startedRound(1)) != nil {
		t.Fatal("off returns nothing")
	}
}
