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
		lease := LeaseDetails{Charges: []LeaseCharge{march}, Changes: changes, Receipts: []LeaseReceipt{receipt}}
		if got := lease.keptRent(0, march.StartDate); got != want {
			t.Fatalf("keptRent = %t, want %t", got, want)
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

func TestLEASE_047_RetainedRentForecast(t *testing.T) {
	day := func(month time.Month, d int) time.Time {
		return time.Date(2026, month, d, 0, 0, 0, 0, time.UTC)
	}
	period := func(id string, start time.Time, rent int) LeaseCharge {
		return LeaseCharge{ID: id, Kind: "rent", MonthlyRent: rent, RentPeriod: RentPeriod{StartDate: start}}
	}
	feb := period("feb", day(time.February, 1), 6000)
	march := period("march", day(time.March, 1), 5800)
	march.AdjustedAt = day(time.January, 2)
	april := period("april", day(time.April, 1), 5800)
	april.EndDate = day(time.April, 15)
	topUp := period("supplement", day(time.April, 16), 5800)
	topUp.Supplement = true
	may := period("may", day(time.May, 1), 6500)
	raise := LeaseChange{
		Kind: "rent", ChangedAt: day(time.January, 5), EffectiveStart: feb.StartDate,
		NewMonthlyRent: 6000, NewEndDate: april.EndDate,
	}
	renewal := LeaseChange{
		Kind: "renewal", ChangedAt: day(time.January, 10), EffectiveStart: topUp.StartDate,
		PreviousEndDate: april.EndDate, NewEndDate: day(time.May, 31), NewMonthlyRent: 6500,
	}
	check := func(t *testing.T, lease LeaseDetails, want *LeaseCharge) {
		t.Helper()
		lease.describeRent(feb.StartDate)
		if want == nil {
			if lease.NextRent != nil {
				t.Fatalf("unexpected rent forecast %+v", lease.NextRent)
			}
			return
		}
		if next := lease.NextRent; next == nil || next.MonthlyRent != want.MonthlyRent || !next.StartDate.Equal(want.StartDate) {
			t.Fatalf("next rent = %+v, want %d on %s", next, want.MonthlyRent, want.StartDate)
		}
	}

	t.Run("manual adjustment without payment", func(t *testing.T) {
		check(t, LeaseDetails{Charges: []LeaseCharge{feb, march}, Changes: []LeaseChange{raise}}, nil)
	})
	t.Run("original period with supplement and no active receipt", func(t *testing.T) {
		// A receipt can be voided after renewal but before the rent adjustment.
		later := raise
		later.NewEndDate = renewal.NewEndDate
		later.ChangedAt = day(time.January, 12)
		check(t, LeaseDetails{
			Charges: []LeaseCharge{feb, april, topUp},
			Changes: []LeaseChange{later, renewal},
		}, nil)
	})
	paid := LeaseReceipt{
		RecordedAt:    day(time.January, 1),
		VoidedReceipt: VoidedReceipt{Receipt: Receipt{ChargeID: april.ID, Amount: 2900}},
	}
	t.Run("adjust then renew announces real May change", func(t *testing.T) {
		check(t, LeaseDetails{
			Charges:  []LeaseCharge{feb, march, april, topUp, may},
			Receipts: []LeaseReceipt{paid},
			Changes:  []LeaseChange{renewal, raise},
		}, &may)
	})
	t.Run("renew then adjust skips supplement", func(t *testing.T) {
		later := raise
		later.ChangedAt = day(time.January, 12)
		later.NewEndDate = renewal.NewEndDate
		adjustedMay := may
		adjustedMay.MonthlyRent = later.NewMonthlyRent
		check(t, LeaseDetails{
			Charges:  []LeaseCharge{feb, april, topUp, adjustedMay},
			Receipts: []LeaseReceipt{paid},
			Changes:  []LeaseChange{later, renewal},
		}, nil)
	})
}
