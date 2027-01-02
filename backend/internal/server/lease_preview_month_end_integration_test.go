//go:build integration

package server_test

import "testing"

func TestLEASE_030_AdjustmentPreviewAfterShortFebruary(t *testing.T) {
	_, s, in := leaseFixture(t)
	in.StartDate, in.EndDate, in.MonthlyRent = "2026-01-31", "2026-03-27", 5800
	id := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	details, _ := readDetails(t, s, id)
	if len(details.Charges) != 2 {
		t.Fatalf("got %d charges, want two rent periods", len(details.Charges))
	}
	last := details.Charges[1].Id.String()
	got := readPreview(t, s, adjustmentPreview(asStaff, id, last, 6015))

	// The next boundary is March 31, not March 28. Round 6015/30 to 201 per day.
	checkPreview(t, got, []string{last}, nil, 0, 11428,
		periodDue("2026-02-28", "2026-03-27", 6015, 5628, false, false))
}
