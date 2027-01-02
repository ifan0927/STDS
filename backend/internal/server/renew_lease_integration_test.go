//go:build integration

package server_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

// Each fixture has one lease change after the save. Read the schedule back
// independently of the POST response, including the stored period boundaries.
func checkRenewal(t *testing.T, tx pgx.Tx, s contractServer, id, end string, preview leasePreview, wantRent int) apigen.LeaseDetails {
	t.Helper()
	var previousRent int
	if err := tx.QueryRow(t.Context(), "SELECT monthly_rent FROM leasing_lease WHERE id=$1", id).Scan(&previousRent); err != nil {
		t.Fatal(err)
	}
	before, _ := readDetails(t, s, id)
	if !slices.Contains(before.AllowedActions, renewAction) {
		t.Errorf("renewal missing from %v", before.AllowedActions)
	}
	audit := leaseAuditStart(t, tx)
	saveRent(t, s, renewLease(asStaff, id, end, 6000, preview.PreviewToken))
	var renewedRent int
	if err := tx.QueryRow(t.Context(), "SELECT monthly_rent FROM leasing_lease WHERE id=$1", id).Scan(&renewedRent); err != nil {
		t.Fatal(err)
	}
	if renewedRent != 6000 {
		t.Errorf("stored monthly rent after renewal = %d, want 6000", renewedRent)
	}
	got, body := readDetails(t, s, id)
	kept := len(before.RentCharges) - len(preview.ReplacedChargeIDs)
	if got.EndDate.String() != end || got.MonthlyRent != wantRent || got.RentTotalAmount != preview.TotalAmount ||
		len(got.RentCharges) != kept+len(preview.NewPeriods) ||
		len(got.Charges) != len(before.Charges)-len(preview.ReplacedChargeIDs)+len(preview.NewPeriods) {
		t.Fatalf("wrong renewed terms or schedule: %s", body)
	}
	if !reflect.DeepEqual(got.Deposit, before.Deposit) || !reflect.DeepEqual(got.Receipts, before.Receipts) ||
		!reflect.DeepEqual(got.Charges[:kept], before.Charges[:kept]) ||
		!reflect.DeepEqual(got.Charges[len(got.RentCharges):], before.Charges[len(before.RentCharges):]) {
		t.Errorf("deposit, earlier charges or receipts changed: %s", body)
	}
	var marked []string
	var changes, matching, audits, rows int
	err := tx.QueryRow(t.Context(), `SELECT count(*),
		count(*) FILTER (WHERE kind='renewal' AND previous_end_date=$2 AND new_end_date=$3
			AND previous_monthly_rent=$4 AND new_monthly_rent=6000 AND changed_by=$5),
		(SELECT count(*) FROM platform_audit_log WHERE id>$6 AND action='leasing.lease.renew'
			AND actor_id=$5::uuid::text AND target_type='lease' AND target_id=$1::uuid::text),
		(SELECT count(*) FROM leasing_charge WHERE lease_id=$1),
		ARRAY(SELECT c.id::text FROM leasing_charge c JOIN leasing_lease_change ch
			ON ch.id=c.superseded_by_change_id WHERE ch.lease_id=$1)
		FROM leasing_lease_change WHERE lease_id=$1`, id, before.EndDate.Time, got.EndDate.Time, previousRent,
		activeID, audit).Scan(&changes, &matching, &audits, &rows, &marked)
	if err != nil || changes != 1 || matching != 1 || audits != 1 || rows != len(before.Charges)+len(preview.NewPeriods) ||
		!slices.Equal(marked, preview.ReplacedChargeIDs) {
		t.Errorf("changes=%d matching=%d audits=%d charges=%d marked=%v, %v", changes, matching, audits, rows, marked, err)
	}
	for i, want := range preview.NewPeriods {
		c, r := got.Charges[kept+i], got.RentCharges[kept+i]
		if c.Kind != "rent" || c.StartDate == nil || c.EndDate == nil || c.MonthlyRent == nil ||
			r.StartDate != *c.StartDate || r.EndDate != *c.EndDate || r.DueDate != c.DueDate || r.AmountDue != c.AmountDue {
			t.Fatalf("inconsistent charge and rent at %d: %+v, %+v", i, c, r)
		}
		var fullStart string
		err := tx.QueryRow(t.Context(), `SELECT full_period_start_date::text FROM leasing_charge
			WHERE id=$1 AND lease_id=$2 AND superseded_by_change_id IS NULL`, c.Id.String(), id).Scan(&fullStart)
		supplement := fullStart != c.StartDate.String()
		merged := !supplement && !c.StartDate.After(before.EndDate.Time)
		p := periodDue(c.StartDate.String(), c.EndDate.String(), *c.MonthlyRent, c.AmountDue, supplement, merged)
		p["dueDate"] = c.DueDate.String()
		if err != nil || fullStart != c.StartDate.Format("2006-01")+"-01" || !reflect.DeepEqual(p, want) ||
			c.OriginalAmount != c.AmountDue || c.OutstandingAmount != c.AmountDue || c.AdjustedAt != nil ||
			slices.Contains(preview.ReplacedChargeIDs, c.Id.String()) {
			t.Errorf("new charge %+v, full start %s, %v, want %v", c, fullStart, err, want)
		}
	}
	return got
}

func TestLEASE_048_RenewExpiredLease(t *testing.T) {
	tx, s, id, _ := previewFixture(t, "2026-12-31", 5800)
	page := workbench(t, s, asStaff, "?view=expiring", 1, "101")
	if lease := page.Items[0].Lease; lease == nil || lease.Id.String() != id {
		t.Fatalf("expected expiring lease %s, got %+v", id, lease)
	}
	preview := readPreview(t, s, renewalPreview(asStaff, id, "2027-06-30", 6000))
	var periods []previewPeriod
	for month := 1; month <= 6; month++ {
		periods = append(periods, fullMonth(2027, month, 6000))
	}
	checkPreview(t, preview, nil, nil, 0, 105600, periods...)
	checkRenewal(t, tx, s, id, "2027-06-30", preview, 6000)
	workbench(t, s, asStaff, "?view=expiring", 0)
	var matches bool
	err := tx.QueryRow(t.Context(), `SELECT effective_period_start_date='2027-01-01'
		AND changed_at='2027-01-02T00:00:00Z' FROM leasing_lease_change WHERE lease_id=$1`, id).Scan(&matches)
	if err != nil || !matches {
		t.Errorf("wrong effective period or renewal timestamp: %v", err)
	}
}

func TestLEASE_048_SaveMarchAtChargeRent(t *testing.T) {
	for _, tc := range []struct {
		name         string
		paid, manual bool
	}{
		{"LEASE-048 supplement", true, false},
		{"LEASE-048 merge", false, false},
		{"LEASE-048 merge discards manual amount", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, id := marchFixture(t, false)
			if tc.manual {
				insertLeaseRow(t, tx, insertAdjustment, activeID, 2123, 2000, adminID, "2026-03-01T01:00:00Z")
			}
			paid, replaced := 0, []string{activeID}
			march := periodDue("2026-03-01", "2026-03-31", 5800, 5800, false, true)
			if tc.paid {
				insertLeaseRow(t, tx, insertPayment, activeID, 2123, adminID, false)
				paid, replaced = 1, nil
				march = periodDue("2026-03-12", "2026-03-31", 5800, 3677, true, false)
			}
			preview := readPreview(t, s, renewalPreview(asStaff, id, "2026-04-30", 6000))
			checkPreview(t, preview, replaced, nil, paid, 11800, march, fullMonth(2026, 4, 6000))
			checkRenewal(t, tx, s, id, "2026-04-30", preview, 5800)
		})
	}
}

func TestLEASE_048_ReplaceUnpaidSupplement(t *testing.T) {
	tx, s, id := marchFixture(t, true)
	insertLeaseRow(t, tx, insertPayment, activeID, 2123, adminID, false)
	preview := readPreview(t, s, renewalPreview(asStaff, id, "2026-03-31", 6000))
	checkPreview(t, preview, []string{pendingID}, nil, 1, 5800, periodDue("2026-03-12", "2026-03-31", 5800, 3677, true, false))
	checkRenewal(t, tx, s, id, "2026-03-31", preview, 5800)
}

func TestLEASE_048_SaveZeroSupplement(t *testing.T) {
	tx, s, id, ids := previewFixture(t, "2026-01-30", 5815)
	insertLeaseRow(t, tx, insertPayment, ids[0], 5815, activeID, false)
	preview := readPreview(t, s, renewalPreview(asStaff, id, "2026-01-31", 6000))
	checkPreview(t, preview, nil, nil, 1, 5815, periodDue("2026-01-31", "2026-01-31", 5815, 0, true, false))
	got := checkRenewal(t, tx, s, id, "2026-01-31", preview, 5815)
	zero := got.Charges[1]
	req, rec := s.send(adjustCharge(asAdmin, id, zero.Id.String(), 100))
	loadContract(t).validate(t, req, rec)
	var adjusted apigen.AdjustedCharge
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &adjusted) != nil ||
		adjusted.ChargeId != zero.Id || adjusted.OriginalAmount != 0 || adjusted.AmountDue != 100 {
		t.Errorf("adjust zero supplement = %d %s", rec.Code, rec.Body)
	}
}

func TestLEASE_048_RenewReplay(t *testing.T) {
	tx, s, id, _ := adjustmentFixture(t)
	preview := readPreview(t, s, renewalPreview(asAdmin, id, "2026-03-31", 6000))
	request := renewLease(asAdmin, id, "2026-03-31", 6000, preview.PreviewToken)
	before := leaseAuditStart(t, tx)
	first := saveRent(t, s, request)
	defer expectRentUnchanged(t, tx)()
	if again := saveRent(t, s, request); again != first {
		t.Errorf("replay = %s, want %s", again, first)
	}
	var changes, audits, matching int
	err := tx.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM leasing_lease_change WHERE lease_id=$1::uuid),
		count(*), count(*) FILTER (WHERE action='leasing.lease.renew' AND actor_id=$2 AND target_type='lease' AND target_id=$1::uuid::text)
		FROM platform_audit_log WHERE id > $3`, id, adminID, before).Scan(&changes, &audits, &matching)
	if err != nil || changes != 1 || audits != 1 || matching != 1 {
		t.Errorf("changes=%d audits=%d matching=%d, %v", changes, audits, matching, err)
	}
	_, rec := s.send(renewLease(asAdmin, id, "2026-04-30", 6000, preview.PreviewToken))
	if rec.Code != 422 || decodeProblem(t, rec).Code != "platform.idempotency_key_reused" {
		t.Errorf("changed input on replay = %d %s", rec.Code, rec.Body)
	}
}
