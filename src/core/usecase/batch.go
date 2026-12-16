package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
)

// minRawTextChars is the shortest raw blob a JM may submit. Mirrors the
// frontend's MIN_RAW_CHARS.
const minRawTextChars = 20

// BatchService handles JM batch workflows.
type BatchService struct {
	repo ports.Store
	log  *slog.Logger
}

func NewBatchService(repo ports.Store, log *slog.Logger) *BatchService {
	return &BatchService{repo: repo, log: log}
}

// Submit allows a JM to submit a batch, as either an already-split array of
// jokes or an unsplit raw blob for Marketing to split. Exactly one of the two
// must be supplied.
func (s *BatchService) Submit(ctx context.Context, userID, roundID, teamID int64, jokes []string, rawText string) (*domain.Batch, error) {
	hasJokes := len(jokes) > 0
	hasRaw := strings.TrimSpace(rawText) != ""

	switch {
	case hasJokes && hasRaw:
		return nil, domain.NewValidationError("jokes", "supply either jokes or raw_text, not both")
	case !hasJokes && !hasRaw:
		return nil, domain.NewValidationError("jokes", "either jokes or raw_text required")
	}

	if hasRaw {
		if len([]rune(strings.TrimSpace(rawText))) < minRawTextChars {
			return nil, domain.NewValidationError("raw_text",
				fmt.Sprintf("at least %d characters required", minRawTextChars))
		}
	}

	for i, j := range jokes {
		if j == "" {
			return nil, domain.NewValidationError("jokes", fmt.Sprintf("joke %d is empty", i))
		}
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Role == nil || *user.Role != domain.RoleJM {
		return nil, domain.NewForbiddenError("user must be JM")
	}
	if user.TeamID == nil || *user.TeamID != teamID {
		return nil, domain.NewForbiddenError("user not on this team")
	}

	round, err := s.repo.GetRoundByID(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if round.Status != domain.RoundActive || domain.PracticeExpired(round, time.Now()) {
		return nil, domain.NewConflictError("round not active")
	}

	// Lean pull rule: with a WIP limit, the Joke Maker cannot push another
	// batch (split or raw) while Marketing already has wip_limit batches waiting.
	if round.MarketMode.IsLean() && round.WIPLimit > 0 {
		waiting, err := s.repo.CountSubmittedBatchesForTeam(ctx, roundID, teamID)
		if err != nil {
			return nil, err
		}
		if waiting >= round.WIPLimit {
			return nil, domain.NewConflictError(fmt.Sprintf(
				"WIP_LIMIT_REACHED: %d of %d batches waiting", waiting, round.WIPLimit))
		}
	}

	// Batch-size rules need a joke count, which a raw blob does not have yet. On the raw
	// path they are enforced in MarketingService.Split (task 3), the first point where the
	// count exists.
	if hasJokes {
		// R1: exact batch_size. R2+: up to batch_size (cap).
		if round.RoundNumber == 1 {
			if len(jokes) != round.BatchSize {
				return nil, domain.NewValidationError("jokes", fmt.Sprintf("expected %d jokes", round.BatchSize))
			}
		} else if len(jokes) > round.BatchSize {
			return nil, domain.NewValidationError("jokes", fmt.Sprintf("expected up to %d jokes", round.BatchSize))
		}
	}

	if err := s.repo.EnsureTeamRoundState(ctx, roundID, teamID); err != nil {
		return nil, err
	}
	return s.repo.CreateBatch(ctx, roundID, teamID, jokes, rawText)
}

// List returns batches submitted by a team (JM or Marketing on that team).
func (s *BatchService) List(ctx context.Context, roundID, teamID, userID int64) ([]domain.Batch, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.TeamID == nil || *user.TeamID != teamID {
		return nil, domain.NewForbiddenError("user not on this team")
	}
	if user.Role == nil || (*user.Role != domain.RoleJM && *user.Role != domain.RoleMarketing) {
		return nil, domain.NewForbiddenError("user must be JM or MARKETING")
	}
	return s.repo.ListBatchesByTeam(ctx, roundID, teamID)
}
