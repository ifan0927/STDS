//go:build testlogin

package api

import (
	"encoding/json"
	"net/http"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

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
		token, err := a.App.TestLogin.Login.Execute(r.Context(), application.TestLoginInput{
			Email: req.Email, Name: req.Name, Roles: req.Roles,
		})
		if err != nil {
			WriteProblem(w, r, err)
			return
		}
		a.setSessionCookie(w, token)
		w.WriteHeader(http.StatusNoContent)
	})
}
