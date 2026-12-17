package domain_test

import (
	"errors"
	"fmt"
	"testing"

	"stds/backend/internal/platform/domain"
)

func TestAsErrors(t *testing.T) {
	code := domain.ErrForbidden
	one := domain.New(code)
	many := domain.Errors{domain.AtField(code, "a"), domain.AtField(code, "b")}

	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"plain error", errors.New("boom"), 0},
		{"single", one, 1},
		{"wrapped single", fmt.Errorf("ctx: %w", one), 1},
		{"many", many, 2},
		{"wrapped many", fmt.Errorf("ctx: %w", many), 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := len(domain.AsErrors(tt.err)); got != tt.want {
				t.Errorf("AsErrors() returned %d errors, want %d", got, tt.want)
			}
		})
	}
}

func TestErrorsOrNil(t *testing.T) {
	var errs domain.Errors
	if errs.OrNil() != nil {
		t.Error("empty Errors.OrNil() should be nil")
	}
	errs = append(errs, domain.AtField(domain.ErrForbidden, "x"))
	if errs.OrNil() == nil {
		t.Error("non-empty Errors.OrNil() should not be nil")
	}
}

func TestCodeComesOnlyFromDefine(t *testing.T) {
	c := domain.ErrForbidden
	if !c.Defined() || c.ID() != "platform.forbidden" || c.Kind() != domain.KindForbidden || c.Message() == "" {
		t.Errorf("ErrForbidden = %q/%d/%q defined=%v", c.ID(), c.Kind(), c.Message(), c.Defined())
	}
	if (domain.Code{}).Defined() {
		t.Error("the zero Code reports itself as defined")
	}
}
