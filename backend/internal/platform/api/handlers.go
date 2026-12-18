package api

import (
	"context"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application"
)

// Handlers implements the platform module's part of apigen.StrictServerInterface.
type Handlers struct {
	App *application.Service
}

// GetMe returns the current actor and the actions they may perform.
func (h Handlers) GetMe(ctx context.Context, _ apigen.GetMeRequestObject) (apigen.GetMeResponseObject, error) {
	actor, err := ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.App.ViewProfile.Execute(ctx, actor, struct{}{})
	if err != nil {
		return nil, err
	}
	return apigen.GetMe200JSONResponse{
		UserId:         p.UserID,
		Email:          p.Email,
		DisplayName:    p.DisplayName,
		Roles:          convertStrings[apigen.Role](p.Roles),
		AllowedActions: convertStrings[string](p.AllowedActions),
	}, nil
}

// convertStrings converts between string types. The result is never nil,
// so an empty list is sent as [], not null.
func convertStrings[To ~string, From ~string](in []From) []To {
	out := make([]To, len(in))
	for i, v := range in {
		out[i] = To(v)
	}
	return out
}
