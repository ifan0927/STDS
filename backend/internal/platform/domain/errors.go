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

// Kind classifies a failure. The API layer maps each kind to an HTTP status;
// a test checks that every kind in Kinds has one.
type Kind int

const (
	KindInvalid         Kind = iota + 1 // input breaks a business rule
	KindNotFound                        // the target does not exist or is out of scope
	KindConflict                        // the target's current state forbids the change
	KindForbidden                       // the actor may not perform the action
	KindUnauthenticated                 // no valid login
	KindInternal                        // unexpected failure; details stay in the logs
)

// Kinds lists every Kind. A catalog test checks it against the constants.
func Kinds() []Kind {
	return []Kind{KindInvalid, KindNotFound, KindConflict, KindForbidden, KindUnauthenticated, KindInternal}
}

// Code identifies one kind of business failure. Its fields are unexported,
// so the only way to obtain a code other than the zero value is Define;
// every such code is therefore registered. Define codes once, as
// package-level variables of the owning module's domain package (checked
// in internal/catalog).
type Code struct {
	id      string // "<module>.<snake_case_name>", stable across releases
	kind    Kind
	message string // Traditional Chinese text shown to the user as-is
}

// ID is "<module>.<snake_case_name>", stable across releases.
func (c Code) ID() string { return c.id }

// Kind classifies the failure.
func (c Code) Kind() Kind { return c.kind }

// Message is the Traditional Chinese text shown to the user as-is.
func (c Code) Message() string { return c.message }

// Defined reports whether c came from Define. The zero Code did not; the
// API layer treats it as an internal error.
func (c Code) Defined() bool { return c.id != "" }

var registry []Code

// Define registers a code. Uniqueness and completeness are verified by tests
// (see RegisteredCodes), not at runtime.
func Define(id string, kind Kind, message string) Code {
	c := Code{id: id, kind: kind, message: message}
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
		return e.Code.ID()
	}
	return e.Code.ID() + " (" + e.Field + ")"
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
