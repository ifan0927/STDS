package application

import (
	"context"

	"stds/backend/internal/platform/application/usecase"
)

// Profile describes the current actor and what they may do.
type Profile struct {
	UserID         string
	Email          string
	DisplayName    string
	Roles          []usecase.Role
	AllowedActions []usecase.Action
}

func (u *userCases) viewProfile(ctx context.Context, c usecase.Call, _ struct{}) (Profile, error) {
	r, err := u.store.UserByID(ctx, c.Actor.UserID)
	if err != nil {
		return Profile{}, err
	}
	return Profile{
		UserID:         c.Actor.UserID,
		Email:          r.Email,
		DisplayName:    r.DisplayName,
		Roles:          c.Actor.Roles,
		AllowedActions: usecase.AllowedActions(c.Actor),
	}, nil
}
