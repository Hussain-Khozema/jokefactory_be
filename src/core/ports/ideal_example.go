package ports

import (
	"context"

	"jokefactory/src/core/domain"
)

// IdealJokeDraft is a joke written to match an ideal profile, before it is graded.
type IdealJokeDraft struct {
	Title string
	Text  string
}

// IdealJokeWriter writes one example joke (and its title) aimed at every
// category of an ideal profile, so the instructor can see what they set.
type IdealJokeWriter interface {
	WriteIdealJoke(ctx context.Context, profile domain.IdealProfile) (IdealJokeDraft, error)
}
