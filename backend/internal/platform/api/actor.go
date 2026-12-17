package api

import (
	"context"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

type actorKey struct{}

// WithActor stores the authenticated actor in ctx. The login middleware
// calls it; tests use it to act as a given user.
func WithActor(ctx context.Context, a usecase.Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the authenticated actor, or platform.unauthenticated.
func ActorFrom(ctx context.Context) (usecase.Actor, error) {
	if a, ok := ctx.Value(actorKey{}).(usecase.Actor); ok && a.UserID != "" {
		return a, nil
	}
	return usecase.Actor{}, domain.New(domain.ErrUnauthenticated)
}
