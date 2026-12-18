//go:build testlogin

package application

import (
	"context"
	"slices"
	"strconv"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// TestLoginCompiled reports whether this binary contains the test login
// double. Only builds with the testlogin tag do.
const TestLoginCompiled = true

// TestLoginInput names the user to log in as and the roles to give them.
type TestLoginInput struct {
	Email string
	Name  string
	Roles []usecase.Role
}

// TestLogin is the test login double. It is compiled only with the
// testlogin tag, and the server refuses to route to it unless APP_ENV is
// development or test.
type TestLogin struct {
	// Login logs in as any user without Google and returns the session
	// token. The session is marked as created by the double.
	Login usecase.Exempt[TestLoginInput, string]
}

// newTestLogin builds the double. It logs in like the Google login, minus
// Google: the same rules for the user, the requested roles instead of the
// bootstrap, no refresh token.
func newTestLogin(deps *usecase.Deps, f *authFlows) TestLogin {
	return TestLogin{Login: usecase.NewExempt(deps, usecase.ActionLoginTest,
		usecase.NoAudit[TestLoginInput, string](), usecase.NoPrepare[TestLoginInput],
		func(ctx context.Context, c usecase.Call, in TestLoginInput) (string, error) {
			if err := checkTestLoginRoles(in.Roles); err != nil {
				return "", err
			}
			// Checked before normalizing, which trims surrounding control
			// characters such as a tab or a newline.
			if err := domain.CheckLoginEmail(in.Email); err != nil {
				return "", err
			}
			email := domain.NormalizeEmail(in.Email)
			user, err := f.loginUser(ctx, Identity{
				Subject: "test:" + email, Email: email, EmailVerified: true, Name: in.Name,
			}, c.Now)
			if err != nil {
				return "", err
			}
			for _, role := range in.Roles {
				if err := f.store.GrantRole(ctx, user.ID, role, c.Now); err != nil {
					return "", err
				}
			}
			token := randomToken()
			err = f.store.CreateSession(ctx, hashToken(token), Session{
				UserID: user.ID, Provider: SessionProviderTest, Times: domain.NewSessionTimes(c.Now),
			})
			if err != nil {
				return "", err
			}
			return token, nil
		})}
}

// checkTestLoginRoles refuses roles that do not exist. The double grants
// roles directly, without the role assignment rules, and an unknown role
// once stored would break every response that lists roles.
func checkTestLoginRoles(roles []usecase.Role) error {
	var errs domain.Errors
	for i, role := range roles {
		if !slices.Contains(usecase.Roles(), role) {
			errs = append(errs, domain.AtField(domain.ErrRoleUnknown, "roles["+strconv.Itoa(i)+"]"))
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}
