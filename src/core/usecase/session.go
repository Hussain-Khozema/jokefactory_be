package usecase

import (
	"context"
	"log/slog"

	"jokefactory/src/core/domain"
	"jokefactory/src/core/ports"
)

// SessionService handles join/me flows.
type SessionService struct {
	repo ports.Store
	log  *slog.Logger
}

const firstRoundID int64 = 1

func NewSessionService(repo ports.Store, log *slog.Logger) *SessionService {
	return &SessionService{repo: repo, log: log}
}

type SessionJoinResult struct {
	User *domain.User
}

// Join registers a user into the latest round as waiting.
func (s *SessionService) Join(ctx context.Context, displayName string) (*SessionJoinResult, error) {
	// Idempotent "login": reuse existing user if the display name already exists.
	var user *domain.User
	user, err := s.repo.GetUserByDisplayName(ctx, displayName)
	if err != nil {
		if domain.IsNotFound(err) {
			user, err = s.repo.CreateUser(ctx, displayName)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else if user.Role != nil && *user.Role == domain.RoleInstructor {
		// Avoid logging into instructor accounts from the student join flow.
		// Create a fresh user with the same display name but no role.
		user, err = s.repo.CreateUser(ctx, displayName)
		if err != nil {
			return nil, err
		}
	}

	// Preserve existing status; only set to WAITING for brand-new users lacking a status.
	if user.Status == "" {
		if err := s.repo.UpdateUserStatus(ctx, user.ID, domain.ParticipantWaiting); err != nil {
			s.log.Error("join: update user status failed", "user_id", user.ID, "error", err)
			return nil, err
		}
		// Refresh status in the returned struct
		user.Status = domain.ParticipantWaiting
	}

	return &SessionJoinResult{
		User: user,
	}, nil
}

// SetWalkthrough records how far a user is in their role's guided tour.
func (s *SessionService) SetWalkthrough(ctx context.Context, userID int64, status domain.WalkthroughStatus) error {
	if status != domain.WalkthroughStarted && status != domain.WalkthroughDone {
		return domain.NewValidationError("status", "must be STARTED or DONE")
	}
	return s.repo.SetWalkthrough(ctx, userID, status)
}

type SessionMeResult struct {
	User      *domain.User
	Teammates []ports.TeamMember
}

// Me returns session info for a user.
func (s *SessionService) Me(ctx context.Context, userID int64) (*SessionMeResult, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	roundOneEnded := false
	roundOne, err := s.repo.GetRoundByID(ctx, firstRoundID)
	if err != nil {
		if !domain.IsNotFound(err) {
			return nil, err
		}
	} else if roundOne.Status == domain.RoundEnded {
		roundOneEnded = true
	}

	var teammates []ports.TeamMember
	if roundOneEnded && user.TeamID != nil {
		members, err := s.repo.ListTeamMembers(ctx, *user.TeamID)
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			// Exclude the requesting user from their teammate list.
			if m.UserID == user.ID {
				continue
			}
			teammates = append(teammates, m)
		}
	}

	return &SessionMeResult{
		User:      user,
		Teammates: teammates,
	}, nil
}
