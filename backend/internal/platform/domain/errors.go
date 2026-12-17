// Package domain holds the platform module's pure business types and the
// error model shared by every module's domain layer.
//
// Domain code never panics for business failures. It returns *Error (one
// failure) or Errors (several field failures) carrying a registered Code.
package domain

import (
	"errors"
	"strings"
)

// Kind classifies a failure. The API layer maps each kind to an HTTP status.
type Kind int

const (
	KindInvalid         Kind = iota + 1 // input breaks a business rule
	KindNotFound                        // the target does not exist or is out of scope
	KindConflict                        // the target's current state forbids the change
	KindForbidden                       // the actor may not perform the action
	KindUnauthenticated                 // no valid login
	KindInternal                        // unexpected failure; details stay in the logs
)

// Code identifies one kind of business failure. Define codes once, as
// package-level variables in the owning module's errors.go.
type Code struct {
	ID      string // "<module>.<snake_case_name>", stable across releases
	Kind    Kind
	Message string // Traditional Chinese text shown to the user as-is
}

var registry []Code

// Define registers a code. Uniqueness and completeness are verified by tests
// (see RegisteredCodes), not at runtime.
func Define(id string, kind Kind, message string) Code {
	c := Code{ID: id, Kind: kind, Message: message}
	registry = append(registry, c)
	return c
}

// RegisteredCodes returns every code defined so far, in definition order.
func RegisteredCodes() []Code {
	return append([]Code(nil), registry...)
}

// Error is a single business failure, optionally tied to an input field.
type Error struct {
	Code  Code
	Field string // JSON field path such as "name" or "items[0].amount"; empty if not field-specific
}

func (e *Error) Error() string {
	if e.Field == "" {
		return e.Code.ID
	}
	return e.Code.ID + " (" + e.Field + ")"
}

// New returns an error for code that is not tied to a field.
func New(code Code) *Error { return &Error{Code: code} }

// AtField returns an error for code tied to field.
func AtField(code Code, field string) *Error { return &Error{Code: code, Field: field} }

// Errors collects several failures, typically from validating one input.
type Errors []*Error

func (es Errors) Error() string {
	parts := make([]string, len(es))
	for i, e := range es {
		parts[i] = e.Error()
	}
	return strings.Join(parts, "; ")
}

// OrNil returns nil when es is empty, so validators can end with
// `return errs.OrNil()`.
func (es Errors) OrNil() error {
	if len(es) == 0 {
		return nil
	}
	return es
}

// AsErrors extracts business failures from err. It returns nil if err holds
// no *Error or Errors.
func AsErrors(err error) Errors {
	var many Errors
	if errors.As(err, &many) {
		return many
	}
	var one *Error
	if errors.As(err, &one) {
		return Errors{one}
	}
	return nil
}
