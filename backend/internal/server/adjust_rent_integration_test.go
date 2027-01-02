//go:build integration

package server_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

func saveRent(t *testing.T, s contractServer, request contractRequest) string {
	t.Helper()
	req, rec := s.send(request)
	if rec.Code != 200 {
		t.Fatalf("save rent = %d %s", rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	return rec.Body.String()
}

func roomPrices(t *testing.T, tx pgx.Tx) string {
	t.Helper()
	var prices string
	err := tx.QueryRow(t.Context(), "SELECT jsonb_agg(r ORDER BY room_id, cycle)::text FROM leasing_room_rent r").Scan(&prices)
	if err != nil {
		t.Fatal(err)
	}
	return prices
}

func TestLEASE_047_SaveMatchesPreview(t *testing.T) {
	tx, s, id, ids := previewFixture(t, "2026-06-11", 5800)
	insertLeaseRow(t, tx, insertAdjustment, ids[2], 5800, 5000, adminID, "2026-03-01T00:00:00Z")
	insertLeaseRow(t, tx, insertPayment, ids[3], 1000, activeID, false)
	receipt := insertLeaseRow(t, tx, insertPayment, ids[4], 500, activeID, false)
	insertLeaseRow(t, tx, insertVoid, receipt, adminID, "誤收", nil)
	propertyResponse(t, s, propertyCommand(asStaff, pendingID, "end"), 200)
	before, _ := readDetails(t, s, id)
	checkRentActions(t, before, ids[0], ids[1], ids[2], ids[4], ids[5])
	prices := roomPrices(t, tx)
	preview := readPreview(t, s, adjustmentPreview(asStaff, id, ids[1], 6000))
	checkPreview(t, preview, []string{ids[1], ids[4], ids[5]}, []string{ids[2]}, 1, 30800,
		fullMonth(2026, 2, 6000), fullMonth(2026, 5, 6000),
		periodDue("2026-06-01", "2026-06-11", 6000, 2200, false, false))
	saveRent(t, s, adjustRent(asStaff, id, ids[1], 6000, preview.PreviewToken))

	got, body := readDetails(t, s, id)
	if got.MonthlyRent != 6000 || got.AmountDue != 6000 || got.RentTotalAmount != preview.TotalAmount ||
		len(got.RentCharges) != 6 || len(got.Charges) != 7 {
		t.Fatalf("wrong terms or schedule: %s", body)
	}
	if prices != roomPrices(t, tx) || !reflect.DeepEqual(got.Deposit, before.Deposit) ||
		!reflect.DeepEqual(got.Receipts, before.Receipts) {
		t.Error("room prices, deposit or receipt history changed")
	}
	var outstanding int
	for i, c := range got.Charges {
		old := before.Charges[i]
		j := slices.Index(preview.ReplacedChargeIDs, old.Id.String())
		if j < 0 && !reflect.DeepEqual(old, c) {
			t.Errorf("retained charge %d changed from %+v to %+v", i, old, c)
		}
		if c.Kind != "rent" {
			continue
		}
		outstanding += c.OutstandingAmount
		r := got.RentCharges[i]
		if c.StartDate == nil || c.EndDate == nil || c.MonthlyRent == nil ||
			r.StartDate != *c.StartDate || r.EndDate != *c.EndDate || r.DueDate != c.DueDate || r.AmountDue != c.AmountDue {
			t.Fatalf("rent and charge disagree at %d: %+v, %+v", i, r, c)
		}
		if j >= 0 {
			p := periodDue(c.StartDate.String(), c.EndDate.String(), *c.MonthlyRent, c.AmountDue, false, false)
			p["dueDate"] = c.DueDate.String()
			if slices.Contains(ids, c.Id.String()) || c.OriginalAmount != c.AmountDue ||
				c.OutstandingAmount != c.AmountDue || !reflect.DeepEqual(p, preview.NewPeriods[j]) {
				t.Errorf("charge %+v does not replace %s as previewed: %v", c, old.Id, preview.NewPeriods[j])
			}
		}
	}
	if outstanding != preview.TotalAmount-1000 {
		t.Errorf("outstanding rent = %d, want %d", outstanding, preview.TotalAmount-1000)
	}
	page := workbench(t, s, asStaff, "?view=due", 1, "101")
	checkWorkbenchDue(t, page.Items[0], id, "2026-01-01", 366, outstanding, 9300)

	var marked []string
	err := tx.QueryRow(t.Context(), `SELECT array_agg(c.id::text ORDER BY c.period_start_date)
		FROM leasing_charge c JOIN leasing_lease_change ch ON ch.id=c.superseded_by_change_id
		WHERE ch.lease_id=$1 AND ch.kind='rent' AND ch.effective_period_start_date='2026-02-01'
		AND ch.previous_end_date='2026-06-11' AND ch.new_end_date=ch.previous_end_date
		AND ch.previous_monthly_rent=5800 AND ch.new_monthly_rent=6000
		AND ch.changed_by=$2 AND ch.changed_at='2027-01-02T00:00:00Z'`, id, activeID).Scan(&marked)
	if err != nil || !slices.Equal(marked, preview.ReplacedChargeIDs) {
		t.Errorf("marked by expected change = %v, %v, want %v", marked, err, preview.ReplacedChargeIDs)
	}
}

func TestLEASE_047_AdjustRentReplay(t *testing.T) {
	tx, s, id, ids := adjustmentFixture(t)
	preview := readPreview(t, s, adjustmentPreview(asAdmin, id, ids[0], 6000))
	request := adjustRent(asAdmin, id, ids[0], 6000, preview.PreviewToken)
	before := leaseAuditStart(t, tx)
	first := saveRent(t, s, request)
	if again := saveRent(t, s, request); again != first {
		t.Errorf("replay = %s, want %s", again, first)
	}
	var changes, audits, matching int
	err := tx.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM leasing_lease_change WHERE lease_id=$1::uuid),
		count(*), count(*) FILTER (WHERE action='leasing.lease.adjust_rent' AND actor_id=$2 AND target_type='lease' AND target_id=$1::uuid::text)
		FROM platform_audit_log WHERE id > $3`, id, adminID, before).Scan(&changes, &audits, &matching)
	if err != nil || changes != 1 || audits != 1 || matching != 1 {
		t.Errorf("changes=%d audits=%d matching=%d, %v", changes, audits, matching, err)
	}
}

func checkRentActions(t *testing.T, details apigen.LeaseDetails, eligible ...string) {
	t.Helper()
	allowed := len(eligible) > 0
	if slices.Contains(details.AllowedActions, adjustRentAction) != allowed {
		t.Errorf("lease actions %v, want adjustable=%t", details.AllowedActions, allowed)
	}
	var reasons []string
	for _, b := range details.BlockedActions {
		if b.Action == adjustRentAction {
			reasons = append(reasons, b.Reason)
		}
	}
	if allowed && len(reasons) != 0 || !allowed && !slices.Equal(reasons, []string{"沒有未收款的期別可供調整"}) {
		t.Errorf("blocked reasons %v, eligible %v", reasons, eligible)
	}
	var got []string
	for _, c := range details.Charges {
		if slices.Contains(c.AllowedActions, adjustRentAction) {
			got = append(got, c.Id.String())
			for _, b := range c.BlockedActions {
				if b.Action == adjustRentAction {
					t.Errorf("eligible charge %s also blocked: %s", c.Id, b.Reason)
				}
			}
		}
	}
	if !slices.Equal(got, eligible) {
		t.Errorf("eligible charges = %v, want %v", got, eligible)
	}
}

func TestLEASE_047_AdjustRentActions(t *testing.T) {
	tx, s, id, ids := adjustmentFixture(t)
	propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
	insertLeaseRow(t, tx, insertAdjustment, ids[0], 5800, 5000, activeID, "2026-01-01T00:00:00Z")
	first := insertLeaseRow(t, tx, insertPayment, ids[0], 100, activeID, false)
	insertLeaseRow(t, tx, insertPayment, ids[1], 500, activeID, false)
	details, _ := readDetails(t, s, id)
	checkRentActions(t, details)
	insertLeaseRow(t, tx, insertVoid, first, adminID, "誤收", nil)
	details, _ = readDetails(t, s, id)
	checkRentActions(t, details, ids[0])
}

func TestLEASE_047_KeepSupplementedPeriod(t *testing.T) {
	tx, s, in := receiptFixture(t)
	id := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-02-01", "2026-03-31", "monthly", 5800, 2)
	const charge = `INSERT INTO leasing_charge
		(lease_id, kind, period_start_date, period_end_date, due_date, amount,
		 cycle, monthly_rent, billing_half_months, full_period_start_date)
		VALUES ($1, 'rent', $2, $3, $2, $4, 'monthly', 5800, 2, $5) RETURNING id`
	feb := insertLeaseRow(t, tx, charge, id, "2026-02-01", "2026-02-28", 5800, "2026-02-01")
	march := insertLeaseRow(t, tx, charge, id, "2026-03-01", "2026-03-11", 2123, "2026-03-01")
	paid := insertLeaseRow(t, tx, insertPayment, march, 2123, activeID, false)
	insertLeaseRow(t, tx, charge, id, "2026-03-12", "2026-03-31", 3677, "2026-03-01")
	insertLeaseRow(t, tx, insertVoid, paid, adminID, "誤收", nil)
	before, _ := readDetails(t, s, id)
	checkRentActions(t, before, feb)
	preview := readPreview(t, s, adjustmentPreview(asAdmin, id, feb, 6000))
	checkPreview(t, preview, []string{feb}, nil, 0, 11800, fullMonth(2026, 2, 6000))
	saveRent(t, s, adjustRent(asAdmin, id, feb, 6000, preview.PreviewToken))
	after, _ := readDetails(t, s, id)
	if len(after.Charges) != 3 || after.Charges[0].Id.String() == feb || after.Charges[0].AmountDue != 6000 ||
		!reflect.DeepEqual(after.Charges[1:], before.Charges[1:]) {
		t.Fatalf("expected only February to change: %+v", after.Charges)
	}
	checkRentActions(t, after, after.Charges[0].Id.String())
}

func TestLEASE_047_AdjustToCurrentRentFromEarlierPeriod(t *testing.T) {
	tx, s, id, ids := adjustmentFixture(t)
	feb := readPreview(t, s, adjustmentPreview(asStaff, id, ids[1], 6000))
	saveRent(t, s, adjustRent(asStaff, id, ids[1], 6000, feb.PreviewToken))
	before, _ := readDetails(t, s, id)
	if before.MonthlyRent != 5800 || before.Charges[0].AmountDue != 5800 || before.Charges[1].AmountDue != 6000 {
		t.Fatalf("expected different January and February rents: %+v", before.Charges)
	}
	jan := readPreview(t, s, adjustmentPreview(asAdmin, id, ids[0], 6000))
	checkPreview(t, jan, []string{ids[0]}, nil, 0, 12000, fullMonth(2026, 1, 6000))
	saveRent(t, s, adjustRent(asAdmin, id, ids[0], 6000, jan.PreviewToken))
	after, _ := readDetails(t, s, id)
	if after.MonthlyRent != 6000 || after.RentTotalAmount != 12000 || after.Charges[0].AmountDue != 6000 ||
		after.Charges[0].Id.String() == ids[0] || !reflect.DeepEqual(after.Charges[1:], before.Charges[1:]) {
		t.Errorf("expected only January to change: %+v", after.Charges)
	}
	var previous, current int
	err := tx.QueryRow(t.Context(), `SELECT ch.previous_monthly_rent, ch.new_monthly_rent
		FROM leasing_charge c JOIN leasing_lease_change ch ON ch.id=c.superseded_by_change_id
		WHERE c.id=$1 AND ch.kind='rent' AND ch.effective_period_start_date='2026-01-01'`, ids[0]).Scan(&previous, &current)
	if err != nil || previous != 5800 || current != 6000 {
		t.Errorf("January change = %d to %d, %v, want 5800 to 6000", previous, current, err)
	}
}
