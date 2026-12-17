//go:build testlogin

package server_test

import (
	"testing"

	"stds/backend/internal/server"
)

// Even in a testlogin build, only development and test may enable it.
func TestTestLoginOnlyInDevelopmentAndTest(t *testing.T) {
	for env, wantErr := range map[string]bool{
		"development": false, "test": false,
		"production": true, "staging": true, "": true, "Production": true,
	} {
		if err := server.CheckTestLogin(env, true); (err != nil) != wantErr {
			t.Errorf("CheckTestLogin(%q, true) = %v, want error=%v", env, err, wantErr)
		}
	}
}
