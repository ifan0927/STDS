package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"stds/backend/internal/apigen"
)

// An error of the generated handler still names its parameter when
// something wrapped it on the way to invalidRequest.
func TestInvalidRequestNamesWrappedGeneratedParam(t *testing.T) {
	err := fmt.Errorf("binding: %w", &apigen.InvalidParamFormatError{ParamName: "page", Err: errors.New("not a number")})
	rec := httptest.NewRecorder()
	invalidRequest(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users?page=x", nil), err)

	var p apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	if rec.Code != http.StatusUnprocessableEntity || p.Code != "platform.invalid_request" || p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Field != "page" {
		t.Errorf("invalidRequest(wrapped) = %d %s, want 422 with one error at field page", rec.Code, rec.Body)
	}
}
