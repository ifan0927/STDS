// Package api adapts the platform module to HTTP: handlers for the
// platform's operations and the cross-cutting HTTP pieces shared by every
// module (problem responses, actor context, request logging).
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

var statusByKind = map[domain.Kind]int{
	domain.KindInvalid:         http.StatusUnprocessableEntity,
	domain.KindNotFound:        http.StatusNotFound,
	domain.KindConflict:        http.StatusConflict,
	domain.KindForbidden:       http.StatusForbidden,
	domain.KindUnauthenticated: http.StatusUnauthorized,
	domain.KindInternal:        http.StatusInternalServerError,
}

// StatusOf returns the HTTP status for a code's kind.
func StatusOf(kind domain.Kind) int {
	if s, ok := statusByKind[kind]; ok {
		return s
	}
	return http.StatusInternalServerError
}

// ProblemFrom converts err into a Problem. Errors that carry no domain code
// become platform.internal. Only their kind and Go type are logged, never
// their message: messages can carry SQL values, provider responses, or
// personal data.
func ProblemFrom(r *http.Request, err error) apigen.Problem {
	errs := domain.AsErrors(err)
	if len(errs) == 0 || slices.ContainsFunc(errs, func(e *domain.Error) bool { return !e.Code.Defined() }) {
		slog.ErrorContext(r.Context(), "unhandled error", append(errorAttrs(r.Context(), err), "error_type", innermostType(err))...)
		errs = domain.Errors{domain.New(domain.ErrInternal)}
	}
	first := errs[0].Code
	p := apigen.Problem{
		Type:   "about:blank",
		Title:  first.Message(),
		Status: StatusOf(first.Kind()),
		Code:   first.ID(),
	}
	if usecase.OperationRefused(err) {
		p.OperationRefused = new(apigen.True)
	}
	if id := RequestID(r.Context()); id != "" {
		p.Instance = &id
	}
	var fields []apigen.FieldError
	for _, e := range errs {
		if e.Field != "" {
			fields = append(fields, apigen.FieldError{Field: e.Field, Code: e.Code.ID(), Message: e.Code.Message()})
		}
	}
	if len(fields) > 0 {
		p.Errors = &fields
	}
	return p
}

// WriteProblem writes err as an application/problem+json response.
func WriteProblem(w http.ResponseWriter, r *http.Request, err error) {
	p := ProblemFrom(r, err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// innermostType names the Go type of the error at the end of err's wrap
// chain, e.g. *pgconn.PgError. It stops at an error that wraps several.
func innermostType(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}
