package api_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"stds/backend/internal/platform/api"
)

// dbError stands for a database error whose message carries row values.
type dbError struct{}

func (dbError) Error() string    { return "duplicate key: email=" + leakedSecret }
func (dbError) SQLState() string { return "23505" }

// An error without a domain code becomes platform.internal, and the log
// names its kind and type but never its message.
func TestProblemLogsOnlyErrorKindAndType(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	for _, err := range []error{
		fmt.Errorf("postgres: create user: %w", dbError{}),
		fmt.Errorf("decrypt: %w", fmt.Errorf("token %s: %w", leakedSecret, errTokenBroken)),
	} {
		p := api.ProblemFrom(httptest.NewRequest(http.MethodGet, "/api/v1/me", nil), err)
		if p.Code != "platform.internal" || p.Status != http.StatusInternalServerError {
			t.Errorf("problem = %+v, want platform.internal", p)
		}
	}
	out := logs.String()
	if strings.Contains(out, leakedSecret) {
		t.Errorf("log contains the error message:\n%s", out)
	}
	for _, want := range []string{"error_kind=db:23505", "error_type=api_test.dbError", "error_kind=internal", "error_type=*errors.errorString"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
}

var errTokenBroken = errors.New("broken")
