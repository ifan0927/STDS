//go:build !testlogin

package application

import "stds/backend/internal/platform/application/usecase"

// TestLoginCompiled reports whether this binary contains the test login
// double. Production builds never use the testlogin build tag.
const TestLoginCompiled = false

// TestLogin is empty: the test login double is not compiled in.
type TestLogin struct{}

func newTestLogin(*usecase.Deps, *authFlows) TestLogin { return TestLogin{} }
