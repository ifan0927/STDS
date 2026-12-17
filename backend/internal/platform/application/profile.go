// Package application holds the platform module's use cases.
package application

import (
	"context"

	"stds/backend/internal/platform/application/usecase"
)

// Profile describes the current actor and what they may do.
type Profile struct {
	UserID         string
	Roles          []usecase.Role
	AllowedActions []usecase.Action
}

// Service exposes the platform module's use cases.
type Service struct {
	ViewProfile usecase.UseCase[struct{}, Profile]
}

// NewService builds the platform use cases.
func NewService(deps *usecase.Deps) *Service {
	return &Service{
		ViewProfile: usecase.New(deps, usecase.ActionProfileView, usecase.NoAudit[struct{}, Profile](),
			func(_ context.Context, c usecase.Call, _ struct{}) (Profile, error) {
				return Profile{
					UserID:         c.Actor.UserID,
					Roles:          c.Actor.Roles,
					AllowedActions: usecase.AllowedActions(c.Actor.Roles),
				}, nil
			}),
	}
}
