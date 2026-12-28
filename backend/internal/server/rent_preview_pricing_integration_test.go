//go:build integration

package server_test

import (
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_032_PreviewRealStoreMissingPricing(t *testing.T) {
	tx, s := roomTestServer(t)
	c := loadContract(t)
	unpriced := addRoom(t, tx, pendingID, "101")
	var missing string
	if err := tx.QueryRow(t.Context(), "SELECT gen_random_uuid()::text").Scan(&missing); err != nil {
		t.Fatal(err)
	}

	req, rec := s.send(rentPreview(asStaff, unpriced, "2026-01-01", "2026-01-31", "monthly", 5800))
	c.validate(t, req, rec)
	p := decodeProblem(t, rec)
	want := apigen.FieldError{
		Field: "cycle", Code: "leasing.lease_cycle_not_priced", Message: "此房間沒有這個繳法的定價，請重新選擇",
	}
	if rec.Code != 409 || p.Code != want.Code || p.Title != want.Message ||
		p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{want}) {
		t.Errorf("room without prices = %d %s, want 409 with only %v", rec.Code, rec.Body, want)
	}

	req, rec = s.send(rentPreview(asStaff, missing, "2026-01-01", "2026-01-31", "monthly", 5800))
	c.validate(t, req, rec)
	p = decodeProblem(t, rec)
	if rec.Code != 404 || p.Code != "leasing.room_not_found" || p.Title != "找不到此房間" || p.Errors != nil {
		t.Errorf("missing room = %d %s, want 404 leasing.room_not_found without field errors", rec.Code, rec.Body)
	}
}
