//go:build !testlogin

package api

import "net/http"

// TestLoginHandler returns nil: the test login double is not compiled in.
func TestLoginHandler(*Auth) http.Handler { return nil }
