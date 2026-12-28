package application

import (
	"errors"
	"testing"

	"stds/backend/internal/platform/application/usecase"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_038_RejectUnknownWorkbenchView(t *testing.T) {
	for _, view := range []string{"unknown", ""} {
		_, err := (leaseCases{}).listWorkbenchRows(t.Context(), usecase.Call{}, WorkbenchFilter{
			View: view, Page: 1, PageSize: 20,
		})
		var got *platform.Error
		if !errors.As(err, &got) || got.Code != platform.ErrInvalidRequest || got.Field != "view" {
			t.Errorf("view %q: got %v, want invalid request on view", view, err)
		}
	}
}
