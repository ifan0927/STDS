//go:build integration

package server_test

import (
	"testing"
	"time"
)

func TestLEASE_047_PrepaidPeriodRetainsRent(t *testing.T) {
	now := time.Date(2026, 1, 31, 15, 59, 0, 0, time.UTC)
	tx, s, in := receiptFixtureAt(t, func() time.Time { return now })
	in.StartDate, in.EndDate = "2026-01-01", "2026-04-30"
	id := createForDetails(t, s, in, receiptDeposit(9300, "", "")).Id.String()
	before, _ := readDetails(t, s, id)
	if before.Changes == nil || len(*before.Changes) != 0 || before.NextRent != nil {
		t.Fatal("unexpected initial history or next rent")
	}
	insertLeaseRow(t, tx, insertPayment, before.Charges[2].Id.String(), 5800, activeID, false)
	feb := before.Charges[1].Id.String()
	preview := readPreview(t, s, adjustmentPreview(asStaff, id, feb, 6000))
	saveRent(t, s, adjustRent(asStaff, id, feb, 6000, preview.PreviewToken))
	check := func(rent, next int, start string) {
		t.Helper()
		got, body := readDetails(t, s, id)
		if got.MonthlyRent != rent || got.AmountDue != rent || got.NextRent == nil || got.NextRent.MonthlyRent != next || got.NextRent.StartDate.String() != start {
			t.Fatalf("wrong terms at %s: %s", now, body)
		}
	}
	check(5800, 6000, "2026-02-01")
	now = now.Add(time.Minute)
	check(6000, 5800, "2026-03-01")
	now = time.Date(2026, 3, 12, 0, 0, 0, 0, time.UTC)
	check(5800, 6000, "2026-04-01")
}

func TestLEASE_048_RenewalAndAdjustmentHistory(t *testing.T) {
	now := time.Date(2026, 12, 22, 16, 0, 0, 0, time.UTC)
	_, s, in := receiptFixtureAt(t, func() time.Time { return now })
	in.StartDate, in.EndDate = "2026-01-01", "2026-12-31"
	id := createForDetails(t, s, in, receiptDeposit(9300, "", "")).Id.String()
	renewal := readPreview(t, s, renewalPreview(asStaff, id, "2027-12-31", 5800))
	saveRent(t, s, renewLease(asStaff, id, "2027-12-31", 5800, renewal.PreviewToken))
	renewed, _ := readDetails(t, s, id)
	if renewed.NextRent != nil {
		t.Fatalf("unchanged rent: %+v", renewed.NextRent)
	}
	renewedAt := now
	now = now.Add(time.Hour)
	july := renewed.Charges[18].Id.String()
	adjustment := readPreview(t, s, adjustmentPreview(asAdmin, id, july, 6000))
	saveRent(t, s, adjustRent(asAdmin, id, july, 6000, adjustment.PreviewToken))
	got, body := readDetails(t, s, id)
	if got.Changes == nil || len(*got.Changes) != 2 || got.NextRent == nil || got.NextRent.StartDate.String() != "2027-07-01" || got.NextRent.MonthlyRent != 6000 {
		t.Fatalf("wrong changes or future rent: %s", body)
	}
	a, r := (*got.Changes)[0], (*got.Changes)[1]
	if a.Kind != "rent" || a.ChangedByName != "管理員" || !a.ChangedAt.Equal(now) ||
		a.EffectiveStart == nil || a.EffectiveStart.String() != "2027-07-01" || a.PreviousEndDate != nil || a.NewEndDate != nil ||
		a.PreviousMonthlyRent != 5800 || a.NewMonthlyRent != 6000 {
		t.Errorf("wrong adjustment: %+v", a)
	}
	if r.Kind != "renewal" || r.ChangedByName != "員工" || !r.ChangedAt.Equal(renewedAt) ||
		r.EffectiveStart != nil || r.PreviousEndDate == nil || r.PreviousEndDate.String() != "2026-12-31" ||
		r.NewEndDate == nil || r.NewEndDate.String() != "2027-12-31" || r.PreviousMonthlyRent != 5800 || r.NewMonthlyRent != 5800 {
		t.Errorf("wrong renewal: %+v", r)
	}
}
