package usecase

import (
	"context"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/domain/scoring"
)

// StartPractice starts the five-minute practice before Round 1: a separate
// round with Round 1's Setup (overlay on top, as for a round's start) and its
// own customer, profile, which the caller draws to differ from Round 1's.
//
// Refused with a conflict when no team is seated, when a round has started, or
// when this game already had its practice.
func (s *InstructorService) StartPractice(ctx context.Context, overlay *PartialRoundConfig, profile domain.IdealProfile) (*domain.Round, error) {
	if err := scoring.ValidateIdealProfile(profile); err != nil {
		return nil, err
	}
	rounds, err := s.repo.ListRounds(ctx)
	if err != nil {
		return nil, err
	}
	base := domain.DefaultRoundConfigFor(1)
	for i := range rounds {
		if rounds[i].Status != domain.RoundConfigured {
			return nil, domain.NewConflictError("practice is only before Round 1")
		}
		if rounds[i].RoundNumber == 1 {
			base = domain.ConfigFromRound(&rounds[i])
		}
	}
	lobby, err := s.repo.GetLobby(ctx, firstRoundID)
	if err != nil {
		return nil, err
	}
	if lobby.Summary.TeamCount == 0 {
		return nil, domain.NewConflictError("no team is seated yet")
	}

	cfg := MergeConfig(&base, overlay)
	if err := validateRoundConfig(&cfg); err != nil {
		return nil, err
	}
	// The insert is what lets only one of two clicks through.
	if _, err := s.repo.InsertPracticeRound(ctx, &cfg); err != nil {
		return nil, err
	}
	if err := s.repo.UpsertIdealProfile(ctx, domain.PracticeRoundID, profile); err != nil {
		return nil, err
	}
	return s.StartRound(ctx, domain.PracticeRoundID)
}

// checkPracticeNotRunning refuses a round's start while practice runs. One
// whose time is up is ended first, so it never blocks Round 1.
func (s *InstructorService) checkPracticeNotRunning(ctx context.Context) error {
	if err := s.repo.EndExpiredPractice(ctx); err != nil {
		return err
	}
	active, err := s.repo.GetActiveRound(ctx)
	if err != nil {
		return err
	}
	if active != nil && active.IsPractice {
		return domain.NewConflictError("PRACTICE_RUNNING: end practice before starting the round")
	}
	return nil
}
