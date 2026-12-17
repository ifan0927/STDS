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
	"stds/backend/internal/platform/domain"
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

// A code that did not come from domain.Define (only the zero Code can be
// made elsewhere) is not shown to the user as a business failure.
func TestProblemTreatsUndefinedCodeAsInternal(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	for name, err := range map[string]error{
		"alone":            domain.New(domain.Code{}),
		"among valid ones": domain.Errors{domain.AtField(domain.ErrInvalidRequest, "a"), domain.AtField(domain.Code{}, "b")},
	} {
		if p := api.ProblemFrom(req, err); p.Code != "platform.internal" || p.Status != http.StatusInternalServerError {
			t.Errorf("%s: problem = %+v, want platform.internal", name, p)
		}
	}
}

var errTokenBroken = errors.New("broken")
