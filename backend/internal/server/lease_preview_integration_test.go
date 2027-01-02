//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/infrastructure/postgres"
)

type previewPeriod map[string]any

func periodDue(start, end string, monthly, amount int, supplement, merged bool) previewPeriod {
	return previewPeriod{
		"startDate": start, "endDate": end, "dueDate": start,
		"monthlyRent": float64(monthly), "amountDue": float64(amount),
		"supplement": supplement, "merged": merged,
	}
}

func fullMonth(year, month, rent int) previewPeriod {
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	return periodDue(first.Format(time.DateOnly), first.AddDate(0, 1, -1).Format(time.DateOnly), rent, rent, false, false)
}

type leasePreview struct {
	ReplacedChargeIDs, KeptAdjustedChargeIDs []string
	NewPeriods                               []previewPeriod
	WithReceipts                             *int
	TotalAmount                              int
	PreviewToken                             string
	fields                                   []string
}

func readPreview(t *testing.T, s contractServer, r contractRequest) leasePreview {
	t.Helper()
	req, rec := s.send(r)
	var got leasePreview
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.PreviewToken == "" ||
		got.ReplacedChargeIDs == nil || got.KeptAdjustedChargeIDs == nil || len(got.NewPeriods) == 0 || got.WithReceipts == nil {
		t.Fatalf("%s = %d %s, want a complete preview", r.path, rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	got.fields = slices.Sorted(maps.Keys(fields))
	for _, key := range []string{"replacedChargeIds", "keptAdjustedChargeIds", "newPeriods", "withReceipts", "totalAmount", "previewToken"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("missing %s in %v", key, got.fields)
		}
	}
	return got
}

func checkPreview(t *testing.T, got leasePreview, replaced, kept []string, paid, total int, periods ...previewPeriod) {
	t.Helper()
	if !slices.Equal(got.ReplacedChargeIDs, replaced) || !slices.Equal(got.KeptAdjustedChargeIDs, kept) ||
		*got.WithReceipts != paid || got.TotalAmount != total || !reflect.DeepEqual(got.NewPeriods, periods) {
		t.Errorf("replaced %v, kept %v, paid %d, total %d, periods %v; want %v, %v, %d, %d, %v",
			got.ReplacedChargeIDs, got.KeptAdjustedChargeIDs, *got.WithReceipts, got.TotalAmount, got.NewPeriods,
			replaced, kept, paid, total, periods)
	}
}

func previewFixture(t *testing.T, end string, monthly int) (pgx.Tx, contractServer, string, []string) {
	t.Helper()
	tx, s, in := receiptFixtureAt(t, func() time.Time { return time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC) })
	in.StartDate, in.EndDate, in.MonthlyRent = "2026-01-01", end, monthly
	id := createForDetails(t, s, in, receiptDeposit(9300, "", "")).Id.String()
	details, _ := readDetails(t, s, id)
	if details.Status != "expired" {
		t.Fatalf("expected expired lease, got %s", details.Status)
	}
	var ids []string
	for _, charge := range details.Charges {
		if charge.Kind == "rent" {
			ids = append(ids, charge.Id.String())
		}
	}
	return tx, s, id, ids
}

func TestLEASE_047_AdjustExpiredLeasePreview(t *testing.T) {
	for _, tc := range []struct {
		name            string
		manual, prepaid bool
		paid, total     int
	}{
		{"LEASE-047 from July", false, false, 0, 70800},
		{"LEASE-047 keep August", true, false, 0, 69800},
		{"LEASE-047 keep August and prepaid October", true, true, 1, 69600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, id, ids := previewFixture(t, "2026-12-31", 5800)
			for _, charge := range ids[:3] {
				insertLeaseRow(t, tx, insertPayment, charge, 5800, activeID, false)
			}
			var replaced, kept []string
			if tc.manual {
				insertLeaseRow(t, tx, insertAdjustment, ids[7], 5800, 5000, activeID, "2026-05-01T01:00:00Z")
				kept = []string{ids[7]}
			}
			if tc.prepaid {
				insertLeaseRow(t, tx, insertPayment, ids[9], 5800, activeID, false)
			}
			var periods []previewPeriod
			for month := 7; month <= 12; month++ {
				if month == 8 && tc.manual || month == 10 && tc.prepaid {
					continue
				}
				replaced = append(replaced, ids[month-1])
				periods = append(periods, fullMonth(2026, month, 6000))
			}
			got := readPreview(t, s, adjustmentPreview(asStaff, id, ids[6], 6000))
			checkPreview(t, got, replaced, kept, tc.paid, tc.total, periods...)
		})
	}
}

func TestLEASE_048_RenewExpiredLeasePreview(t *testing.T) {
	_, s, id, _ := previewFixture(t, "2026-12-31", 5800)
	got := readPreview(t, s, renewalPreview(asAdmin, id, "2027-06-30", 6000))
	var periods []previewPeriod
	for month := 1; month <= 6; month++ {
		periods = append(periods, fullMonth(2027, month, 6000))
	}
	checkPreview(t, got, nil, nil, 0, 105600, periods...)
}

func TestLEASE_048_PartialMarchPreview(t *testing.T) {
	for _, tc := range []struct {
		name        string
		paid, total int
		discount    bool
	}{
		{"LEASE-048 supplement", 3, 69600, false},
		{"LEASE-048 merge", 2, 69600, false},
		{"LEASE-048 retain paid discount", 3, 69477, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, id, ids := previewFixture(t, "2026-03-11", 5800)
			amount := 2123
			if tc.discount {
				amount = 2000
				insertLeaseRow(t, tx, insertAdjustment, ids[2], 2123, amount, adminID, "2026-03-01T01:00:00Z")
			}
			for _, charge := range ids[:2] {
				insertLeaseRow(t, tx, insertPayment, charge, 5800, activeID, false)
			}
			replaced := []string{ids[2]}
			march := periodDue("2026-03-01", "2026-03-31", 5800, 5800, false, true)
			if tc.paid == 3 {
				insertLeaseRow(t, tx, insertPayment, ids[2], amount, activeID, false)
				replaced = nil
				march = periodDue("2026-03-12", "2026-03-31", 5800, 3677, true, false)
			}
			periods := []previewPeriod{march}
			for month := 4; month <= 12; month++ {
				periods = append(periods, fullMonth(2026, month, 5800))
			}
			got := readPreview(t, s, renewalPreview(asStaff, id, "2026-12-31", 5800))
			checkPreview(t, got, replaced, nil, tc.paid, tc.total, periods...)
		})
	}
}

func TestLEASE_048_ZeroSupplementPreview(t *testing.T) {
	tx, s, id, ids := previewFixture(t, "2026-01-30", 5815)
	insertLeaseRow(t, tx, insertPayment, ids[0], 5815, activeID, false)
	got := readPreview(t, s, renewalPreview(asStaff, id, "2026-01-31", 6000))
	checkPreview(t, got, nil, nil, 1, 5815, periodDue("2026-01-31", "2026-01-31", 5815, 0, true, false))
}

// The lease now says 3000. Both segments of March still carry 5800.
func marchFixture(t *testing.T, split bool) (pgx.Tx, contractServer, string) {
	t.Helper()
	tx, s, in := receiptFixture(t)
	end := "2026-03-11"
	if split {
		end = "2026-03-20"
	}
	lease := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-03-01", end, "monthly", 3000, 2)
	rows := [][]any{{activeID, lease, "rent", "2026-03-01", "2026-03-11", "2026-03-01", 2123, "monthly", 5800, 2, "2026-03-01"}}
	if split {
		rows = append(rows, []any{pendingID, lease, "rent", "2026-03-12", end, "2026-03-12", 1737, "monthly", 5800, 2, "2026-03-01"})
	}
	_, err := tx.CopyFrom(t.Context(), pgx.Identifier{"leasing_charge"}, []string{
		"id", "lease_id", "kind", "period_start_date", "period_end_date", "due_date", "amount",
		"cycle", "monthly_rent", "billing_half_months", "full_period_start_date",
	}, pgx.CopyFromRows(rows))
	if err != nil {
		t.Fatal(err)
	}
	return tx, s, lease
}

func TestLEASE_048_PreviewUsesChargeRent(t *testing.T) {
	for _, tc := range []struct {
		name     string
		paid     int
		replaced []string
		march    previewPeriod
	}{
		{"LEASE-048 merge at old rate", 0, []string{activeID}, periodDue("2026-03-01", "2026-03-31", 5800, 5800, false, true)},
		{"LEASE-048 supplement at old rate", 1, nil, periodDue("2026-03-12", "2026-03-31", 5800, 3677, true, false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, id := marchFixture(t, false)
			if tc.paid == 1 {
				insertLeaseRow(t, tx, insertPayment, activeID, 2123, adminID, false)
			}
			got := readPreview(t, s, renewalPreview(asAdmin, id, "2026-04-30", 6000))
			checkPreview(t, got, tc.replaced, nil, tc.paid, 11800, tc.march, fullMonth(2026, 4, 6000))
		})
	}
}

func TestLEASE_048_PreviewsUseStoredChargeTerms(t *testing.T) {
	tx, s, in := receiptFixture(t)
	id := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-01-01", "2026-06-10", "monthly", 5800, 2)
	const charge = `INSERT INTO leasing_charge
		(lease_id, kind, period_start_date, period_end_date, due_date, amount,
		 cycle, monthly_rent, billing_half_months, full_period_start_date)
		VALUES ($1, 'rent', $2, $3, $2, $4, $5, 5800, $6, $7) RETURNING id`
	january := insertLeaseRow(t, tx, charge, id, "2026-01-01", "2026-01-31", 5800, "monthly", 2, "2026-01-01")
	february := insertLeaseRow(t, tx, charge, id, "2026-02-01", "2026-04-30", 14500, "quarterly", 5, "2026-02-01")
	may := insertLeaseRow(t, tx, charge, id, "2026-05-01", "2026-05-31", 5800, "quarterly", 5, "2026-05-01")
	insertLeaseRow(t, tx, insertPayment, may, 5800, activeID, false)
	june := insertLeaseRow(t, tx, charge, id, "2026-06-01", "2026-06-10", 1930, "quarterly", 5, "2026-05-01")

	// The HTTP previews expose dates and amounts but omit the stored billing terms.
	err := postgres.TxRunner{Pool: tx}.InTx(t.Context(), func(ctx context.Context) error {
		schedule, err := (leasing.LeaseStore{}).LeaseRentSchedule(ctx, id)
		if err != nil {
			return err
		}
		want := []struct {
			id         string
			cycle      domain.RentCycle
			halves     int
			startMonth time.Month
			partial    bool
		}{
			{january, domain.Monthly, 2, time.January, false},
			{february, domain.Quarterly, 5, time.February, false},
			{may, domain.Quarterly, 5, time.May, true},
			{june, domain.Quarterly, 5, time.May, true},
		}
		if len(schedule.Charges) != len(want) {
			t.Errorf("got %d charges, want %d", len(schedule.Charges), len(want))
			return nil
		}
		for i, w := range want {
			c := schedule.Charges[i]
			fullStart := domain.Date{Year: 2026, Month: w.startMonth, Day: 1}
			if c.ChargeID != w.id || c.Cycle != w.cycle || c.BillingHalfMonths != w.halves ||
				c.FullPeriodStartDate != fullStart || c.Partial != w.partial {
				t.Errorf("charge %d = %+v, want %+v", i, c, w)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	adjusted := readPreview(t, s, adjustmentPreview(asStaff, id, january, 6000))
	checkPreview(t, adjusted, []string{january, february}, nil, 1, 28730,
		fullMonth(2026, 1, 6000), periodDue("2026-02-01", "2026-04-30", 6000, 15000, false, false))

	// Complete May's quarter at 2.5 months less the paid May charge, then resume monthly billing.
	renewed := readPreview(t, s, renewalPreview(asStaff, id, "2026-08-31", 6000))
	checkPreview(t, renewed, []string{june}, nil, 1, 40800,
		periodDue("2026-06-01", "2026-07-31", 5800, 8700, true, false), fullMonth(2026, 8, 6000))
}

func TestLEASE_048_ExtendUnpaidSupplementPreview(t *testing.T) {
	tx, s, id := marchFixture(t, true)
	insertLeaseRow(t, tx, insertPayment, activeID, 2123, adminID, false)
	got := readPreview(t, s, renewalPreview(asStaff, id, "2026-03-31", 6000))
	checkPreview(t, got, []string{pendingID}, nil, 1, 5800, periodDue("2026-03-12", "2026-03-31", 5800, 3677, true, false))
}

var unavailablePeriod = apigen.FieldError{
	Field: "fromChargeId", Code: "leasing.rent_period_unavailable", Message: "此期別已有收款或已變更，請重新選擇",
}

func TestLEASE_047_SplitPeriodAfterReceiptVoid(t *testing.T) {
	tx, s, id := marchFixture(t, true)
	first := insertLeaseRow(t, tx, insertPayment, activeID, 2123, adminID, false)
	insertLeaseRow(t, tx, insertPayment, pendingID, 1737, adminID, false)
	insertLeaseRow(t, tx, insertVoid, first, adminID, "誤收", nil)
	_, rec := s.send(adjustmentPreview(asStaff, id, activeID, 6000))
	wantVoidProblem(t, rec, 409, unavailablePeriod)
}

func TestLEASE_047_PreviewToken(t *testing.T) {
	for _, operation := range []string{"LEASE-047 adjustment", "LEASE-048 renewal"} {
		t.Run(operation, func(t *testing.T) {
			for _, event := range []string{"unchanged", "receipt", "void receipt", "charge adjustment", "lease change"} {
				t.Run(event, func(t *testing.T) {
					tx, s, id, ids := adjustmentFixture(t)
					// A January receipt does not change the February adjustment preview amounts.
					request := adjustmentPreview(asStaff, id, ids[1], 6100)
					if operation == "LEASE-048 renewal" {
						request = renewalPreview(asStaff, id, "2026-03-31", 6100)
					}
					token := func() string { return readPreview(t, s, request).PreviewToken }
					before := token()
					switch event {
					case "unchanged":
						if token() != before {
							t.Error("token changed without a data change")
						}
						return
					case "receipt":
						insertLeaseRow(t, tx, insertPayment, ids[0], 1000, activeID, false)
					case "void receipt":
						receipt := insertLeaseRow(t, tx, insertPayment, ids[0], 1000, activeID, false)
						paid := token()
						insertLeaseRow(t, tx, insertVoid, receipt, adminID, "誤收", nil)
						if token() == paid {
							t.Error("void did not change the token")
						}
					case "charge adjustment":
						insertLeaseRow(t, tx, insertAdjustment, ids[0], 5800, 5000, adminID, "2026-01-01T00:00:00Z")
					case "lease change":
						insertLeaseRow(t, tx, insertLeaseChange, ids[0], "rent", adminID)
					}
					if token() == before {
						t.Errorf("token still matches the state before %s", event)
					}
				})
			}
		})
	}
}

func TestLEASE_047_PreviewsReadOnly(t *testing.T) {
	tx, s, id, ids := adjustmentFixture(t)
	insertLeaseRow(t, tx, insertAdjustment, ids[0], 5800, 5000, adminID, "2026-01-01T00:00:00Z")
	receipt := insertLeaseRow(t, tx, insertPayment, ids[1], 500, activeID, false)
	insertLeaseRow(t, tx, insertVoid, receipt, adminID, "誤收", nil)
	before := make(map[string]string)
	for _, table := range []string{"leasing_lease", "leasing_lease_change", "leasing_charge", "leasing_charge_adjustment",
		"leasing_receipt", "leasing_receipt_void", "leasing_property", "leasing_room", "platform_audit_log"} {
		before[table] = leaseSnapshot(t, tx, table)
	}
	var fields []string
	for _, tc := range []struct {
		name    string
		request contractRequest
	}{
		{"LEASE-047 read only", adjustmentPreview(asAdmin, id, ids[1], 6000)},
		{"LEASE-048 read only", renewalPreview(asStaff, id, "2026-03-31", 6000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				for table, snapshot := range before {
					if leaseSnapshot(t, tx, table) != snapshot {
						t.Errorf("%s changed after %s", table, tc.request.path)
					}
				}
			}()
			got := readPreview(t, s, tc.request)
			if fields != nil && !slices.Equal(got.fields, fields) {
				t.Errorf("different preview fields: %v and %v", fields, got.fields)
			}
			fields = got.fields
			if *got.WithReceipts != 0 {
				t.Error("voided receipt counted as paid")
			}
		})
	}
}

var renewalEnded = apigen.FieldError{
	Code: "leasing.renewal_property_ended", Message: "此物業已結束代管，不能續約，請先恢復代管",
}

func TestLEASE_014_LeasePreviewsAfterManagementEnds(t *testing.T) {
	_, s, id, ids := adjustmentFixture(t)
	propertyResponse(t, s, propertyCommand(asStaff, pendingID, "end"), 200)
	renew := renewalPreview(asStaff, id, "2026-03-31", 6000)
	t.Run("LEASE-047 adjustment allowed", func(t *testing.T) {
		readPreview(t, s, adjustmentPreview(asStaff, id, ids[0], 6000))
	})
	t.Run("LEASE-014 renewal blocked", func(t *testing.T) {
		_, rec := s.send(renew)
		wantVoidProblem(t, rec, 409, renewalEnded)
	})
	propertyResponse(t, s, propertyCommand(asStaff, pendingID, "restore"), 200)
	readPreview(t, s, renew)
}

func TestLEASE_031_RenewalPreviewOverlap(t *testing.T) {
	tx, s, in := receiptFixture(t)
	in.StartDate, in.EndDate = "2026-01-01", "2026-02-28"
	id := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	next := addLease(t, tx, in.RoomID) // Starts May 1.
	t.Run("LEASE-031 through April 30", func(t *testing.T) {
		readPreview(t, s, renewalPreview(asStaff, id, "2026-04-30", 6000))
	})
	sameDay := renewalPreview(asStaff, id, "2026-05-01", 6000)
	t.Run("LEASE-031 through May 1", func(t *testing.T) {
		_, rec := s.send(sameDay)
		want := overlapError
		want.Field = "endDate"
		wantVoidProblem(t, rec, 409, want)
	})
	t.Run("LEASE-032 calculation before overlap", func(t *testing.T) {
		_, rec := s.send(renewalPreview(asStaff, id, "2046-01-01", 6000))
		wantVoidProblem(t, rec, 422, apigen.FieldError{Field: "endDate", Code: "leasing.lease_too_long", Message: "租期最長 20 年"})
	})
	markLeaseVoided(t, tx, next, activeID, "2026-01-02T01:00:00Z", "誤建")
	readPreview(t, s, sameDay)
}

func TestLEASE_049_PreviewErrorOrder(t *testing.T) {
	missing := apigen.FieldError{Code: "leasing.lease_not_found", Message: "找不到此租約"}
	for _, tc := range []struct {
		name                   string
		missing, voided, ended bool
		status                 int
		want                   apigen.FieldError
	}{
		{"LEASE-047 missing before unavailable", true, false, false, 404, missing},
		{"LEASE-048 missing before invalid end", true, false, false, 404, missing},
		{"LEASE-049 voided before unavailable", false, true, false, 409, leaseAlreadyVoided},
		{"LEASE-049 voided before ended and invalid end", false, true, true, 409, leaseAlreadyVoided},
		{"LEASE-014 ended before invalid end", false, false, true, 409, renewalEnded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, id, _ := adjustmentFixture(t)
			if tc.voided {
				markLeaseVoided(t, tx, id, activeID, "2026-01-02T01:00:00Z", "誤建")
			}
			if tc.ended {
				propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
			}
			if tc.missing {
				id = unknownID
			}
			request := renewalPreview(asStaff, id, "2026-02-28", 6000)
			if tc.name == "LEASE-047 missing before unavailable" || tc.name == "LEASE-049 voided before unavailable" {
				request = adjustmentPreview(asStaff, id, unknownID, 6000)
			}
			_, rec := s.send(request)
			wantVoidProblem(t, rec, tc.status, tc.want)
		})
	}
}

func TestLEASE_032_PreviewCalculationErrors(t *testing.T) {
	tx, s, in := receiptFixture(t)
	in.Cycle, in.BillingHalfMonths = "semiannual", 11
	in.StartDate, in.EndDate = "2026-01-01", "2026-07-01"
	id := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	details, _ := readDetails(t, s, id)
	first, last := details.Charges[0].Id.String(), details.Charges[1].Id.String()
	insertLeaseRow(t, tx, insertPayment, first, 500, activeID, false)
	fraction := apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_due_not_whole", Message: "每期應繳必須是整數元，請調整月租金"}
	zero := apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_due_zero", Message: "月租金太低，有一期的應繳是 0 元，請調整月租金"}
	notLater := apigen.FieldError{Field: "endDate", Code: "leasing.renewal_end_not_later", Message: "新到期日須晚於目前的到期日"}
	for _, tc := range []struct {
		name    string
		request contractRequest
		status  int
		want    apigen.FieldError
	}{
		{"LEASE-047 paid before fractional rent", adjustmentPreview(asStaff, id, first, 5801), 409, unavailablePeriod},
		{"LEASE-047 unknown charge", adjustmentPreview(asStaff, id, unknownID, 6000), 409, unavailablePeriod},
		{"LEASE-047 no change", adjustmentPreview(asStaff, id, last, 5800), 422,
			apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_rent_unchanged", Message: "月租金沒有變更"}},
		{"LEASE-047 fractional", adjustmentPreview(asStaff, id, last, 5801), 422, fraction},
		{"LEASE-047 zero due", adjustmentPreview(asStaff, id, last, 10), 422, zero},
		{"LEASE-048 same end before fractional rent", renewalPreview(asStaff, id, in.EndDate, 5801), 422, notLater},
		{"LEASE-048 earlier end", renewalPreview(asStaff, id, "2026-06-30", 6000), 422, notLater},
		{"LEASE-032 too long before fractional rent", renewalPreview(asStaff, id, "2046-01-01", 5801), 422,
			apigen.FieldError{Field: "endDate", Code: "leasing.lease_too_long", Message: "租期最長 20 年"}},
		{"LEASE-048 fractional", renewalPreview(asStaff, id, "2026-12-31", 5801), 422, fraction},
		{"LEASE-048 zero due", renewalPreview(asStaff, id, "2027-01-01", 10), 422, zero},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rec := s.send(tc.request)
			wantVoidProblem(t, rec, tc.status, tc.want)
		})
	}
}
