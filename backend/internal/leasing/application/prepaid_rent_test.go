package application

import (
	"testing"
	"time"
)

func TestLEASE_047_KeptPrepaidRent(t *testing.T) {
	march := LeaseCharge{
		ID: "march", Kind: "rent", MonthlyRent: 5800,
		RentPeriod: RentPeriod{StartDate: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
	}
	at := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	before, after := at.Add(-time.Hour), at.Add(time.Hour)
	raise := LeaseChange{
		Kind: "rent", ChangedAt: at, NewMonthlyRent: 6000,
		EffectiveStart: march.StartDate.AddDate(0, -1, 0),
		NewEndDate:     march.StartDate.AddDate(0, 2, -1),
	}
	paid := LeaseReceipt{
		RecordedAt:    before,
		VoidedReceipt: VoidedReceipt{Receipt: Receipt{ChargeID: march.ID, Amount: 5800}},
	}
	check := func(t *testing.T, receipt LeaseReceipt, want bool, changes ...LeaseChange) {
		t.Helper()
		lease := LeaseDetails{Changes: changes, Receipts: []LeaseReceipt{receipt}}
		if got := lease.keptPrepaidRent(march); got != want {
			t.Fatalf("keptPrepaidRent = %t, want %t", got, want)
		}
	}

	t.Run("paid before adjustment", func(t *testing.T) {
		check(t, paid, true, raise)
	})
	t.Run("recorded after adjustment despite earlier payment date", func(t *testing.T) {
		late := paid
		late.ReceivedDate, late.RecordedAt = before, after
		check(t, late, false, raise)
	})
	t.Run("void before adjustment", func(t *testing.T) {
		void := paid
		void.VoidedAt = at.Add(-time.Minute)
		check(t, void, false, raise)
	})
	t.Run("void after adjustment", func(t *testing.T) {
		void := paid
		void.VoidedAt = after
		check(t, void, true, raise)
	})
	t.Run("payment belongs to another charge", func(t *testing.T) {
		other := paid
		other.ChargeID = "april"
		check(t, other, false, raise)
	})
	t.Run("latest covering adjustment sets the period rent", func(t *testing.T) {
		latest := raise
		latest.ChangedAt, latest.NewMonthlyRent = after, march.MonthlyRent
		check(t, paid, false, latest, raise)
	})
	t.Run("payment between two covering adjustments", func(t *testing.T) {
		earlier := raise
		earlier.ChangedAt, earlier.NewMonthlyRent = before.Add(-time.Hour), march.MonthlyRent
		check(t, paid, true, raise, earlier)
	})
	t.Run("later adjustment starts in April", func(t *testing.T) {
		april := raise
		april.ChangedAt, april.NewMonthlyRent = after, march.MonthlyRent
		april.EffectiveStart = march.StartDate.AddDate(0, 1, 0)
		check(t, paid, true, april, raise)
	})
	t.Run("period beyond original lease end", func(t *testing.T) {
		short := raise
		short.NewEndDate = march.StartDate.AddDate(0, 0, -1)
		check(t, paid, false, short)
	})
	t.Run("renewal is not a rent adjustment", func(t *testing.T) {
		renewal := raise
		renewal.Kind = "renewal"
		check(t, paid, false, renewal)
	})
	t.Run("announce next real change after prepaid March", func(t *testing.T) {
		february, april := march, march
		february.ID, february.StartDate, february.MonthlyRent = "february", raise.EffectiveStart, 6000
		april.ID, april.StartDate, april.MonthlyRent = "april", march.StartDate.AddDate(0, 1, 0), 6500
		later := raise
		later.ChangedAt, later.EffectiveStart, later.NewMonthlyRent = after, april.StartDate, april.MonthlyRent
		lease := LeaseDetails{
			Charges:  []LeaseCharge{february, march, april},
			Changes:  []LeaseChange{later, raise},
			Receipts: []LeaseReceipt{paid},
		}
		lease.describeRent(february.StartDate)
		if next := lease.NextRent; next == nil || !next.StartDate.Equal(april.StartDate) || next.MonthlyRent != 6500 {
			t.Fatalf("next rent = %+v, want 6500 from April", next)
		}
	})
}
