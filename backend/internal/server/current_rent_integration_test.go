//go:build integration

package server_test

import (
	"testing"
	"time"
)

func TestLEASE_047_PrepaidPeriodRetainsRent(t *testing.T) {
	now := time.Date(2026, 1, 31, 15, 58, 0, 0, time.UTC)
	_, s, in := receiptFixtureAt(t, func() time.Time { return now })
	in.StartDate, in.EndDate = "2026-01-01", "2026-05-31"
	id := createForDetails(t, s, in, receiptDeposit(9300, "", "")).Id.String()
	before, _ := readDetails(t, s, id)
	if before.Changes == nil || len(before.Changes) != 0 || before.NextRent != nil {
		t.Fatal("unexpected initial history or next rent")
	}
	postReceipts(t, s, createReceipts(id, "march", "cash", "2026-01-31",
		receiptItem{before.Charges[2].Id.String(), 5800, false}), 1)
	now = now.Add(time.Minute)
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
	february, body := readDetails(t, s, id)
	if february.MonthlyRent != 6000 || february.AmountDue != 6000 || february.NextRent != nil {
		t.Fatalf("prepaid March must not announce a rent cut: %s", body)
	}

	// Skip March and the unchanged April. May matches its adjustment's new
	// rent, so it is announced without checking the receipt timestamp.
	may := february.Charges[4].Id.String()
	preview = readPreview(t, s, adjustmentPreview(asStaff, id, may, 6500))
	request := adjustRent(asStaff, id, may, 6500, preview.PreviewToken)
	request.idempotencyKey += "-may"
	saveRent(t, s, request)
	check(6000, 6500, "2026-05-01")
	now = now.Add(time.Hour)
	adjusted, _ := readDetails(t, s, id)
	postReceipts(t, s, createReceipts(id, "may", "cash", "2026-02-01",
		receiptItem{adjusted.Charges[4].Id.String(), 6500, false}), 1)
	check(6000, 6500, "2026-05-01")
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
	if got.Changes == nil || len(got.Changes) != 2 || got.NextRent == nil || got.NextRent.StartDate.String() != "2027-07-01" || got.NextRent.MonthlyRent != 6000 {
		t.Fatalf("wrong changes or future rent: %s", body)
	}
	a, r := got.Changes[0], got.Changes[1]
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

func TestLEASE_048_RentForecastAcrossRenewalSupplement(t *testing.T) {
	now := time.Date(2026, 2, 1, 1, 0, 0, 0, time.UTC)
	_, s, in := receiptFixtureAt(t, func() time.Time { return now })
	in.StartDate, in.EndDate = "2026-01-01", "2026-04-15"
	id := createForDetails(t, s, in, receiptDeposit(9300, "", "")).Id.String()
	before, _ := readDetails(t, s, id)
	feb := before.Charges[1].Id.String()
	march := before.Charges[2].Id.String()
	april := before.Charges[3]
	saveRent(t, s, adjustCharge(asStaff, id, march, 5100))
	postReceipts(t, s, createReceipts(id, "april", "cash", "2026-02-01",
		receiptItem{april.Id.String(), april.AmountDue, false}), 1)
	now = now.Add(time.Hour)
	adjustment := readPreview(t, s, adjustmentPreview(asStaff, id, feb, 6000))
	saveRent(t, s, adjustRent(asStaff, id, feb, 6000, adjustment.PreviewToken))
	now = now.Add(time.Hour)
	renewal := readPreview(t, s, renewalPreview(asStaff, id, "2026-05-31", 6500))
	saveRent(t, s, renewLease(asStaff, id, "2026-05-31", 6500, renewal.PreviewToken))

	check := func(want int) {
		t.Helper()
		got, body := readDetails(t, s, id)
		if got.MonthlyRent != want || got.AmountDue != want || got.NextRent == nil ||
			got.NextRent.StartDate.String() != "2026-05-01" || got.NextRent.MonthlyRent != 6500 {
			t.Fatalf("wrong current or future terms at %s: %s", now, body)
		}
		if len(got.Charges) != 7 || got.Charges[2].AmountDue != 5100 ||
			got.Charges[4].StartDate == nil || got.Charges[4].StartDate.String() != "2026-04-16" ||
			got.Charges[4].MonthlyRent == nil || *got.Charges[4].MonthlyRent != 5800 {
			t.Fatalf("missing manual adjustment or old-rent supplement: %s", body)
		}
	}
	check(6000)
	now = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	check(5800)
	now = time.Date(2026, 4, 16, 0, 0, 0, 0, time.UTC)
	check(5800)
}
