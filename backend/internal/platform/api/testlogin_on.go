//go:build testlogin

package api

import (
	"context"
	"encoding/json"
	"net/http"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// TestLoginCompiled reports whether this binary contains the test login
// double. Only builds with the testlogin tag do.
const TestLoginCompiled = true

type testLoginRequest struct {
	Email string         `json:"email"`
	Name  string         `json:"name"`
	Roles []usecase.Role `json:"roles"`
}

// TestLoginHandler logs in as any user without Google, for automated tests.
// It is compiled only with the testlogin tag, and the server refuses to
// enable it unless APP_ENV is development or test.
func TestLoginHandler(a *Auth) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req testLoginRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" {
			WriteProblem(w, r, domain.AtField(domain.ErrInvalidRequest, "email"))
			return
		}
		email := domain.NormalizeEmail(req.Email)
		now := a.Clock().UTC()
		token := randomToken()
		err := a.Tx.InTx(r.Context(), func(ctx context.Context) error {
			user, err := a.Store.UpsertLoginUser(ctx, application.Identity{
				Subject: "test:" + email, Email: email, EmailVerified: true, Name: req.Name,
			}, now)
			if err != nil {
				return err
			}
			for _, role := range req.Roles {
				if err := a.Store.GrantRole(ctx, user.ID, role, now); err != nil {
					return err
				}
			}
			return a.Store.CreateSession(ctx, hashToken(token), application.Session{
				UserID: user.ID, Provider: application.SessionProviderTest, Times: domain.NewSessionTimes(now),
			})
		})
		if err != nil {
			WriteProblem(w, r, err)
			return
		}
		a.setSessionCookie(w, token)
		w.WriteHeader(http.StatusNoContent)
	})
}
