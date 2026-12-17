//go:build !testlogin

package api

import "net/http"

// TestLoginCompiled reports whether this binary contains the test login
// double. Production builds never use the testlogin build tag.
const TestLoginCompiled = false

// TestLoginHandler returns nil: the test login double is not compiled in.
func TestLoginHandler(*Auth) http.Handler { return nil }
