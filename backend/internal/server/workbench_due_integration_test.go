//go:build integration

package server_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

func workbenchRent(t *testing.T, tx pgx.Tx, lease, due string) string {
	t.Helper()
	return insertLeaseRow(t, tx, `INSERT INTO leasing_charge
 (lease_id, kind, period_start_date, period_end_date, due_date, amount,
  cycle, monthly_rent, billing_half_months, full_period_start_date)
 SELECT id, 'rent', $2::date, $2::date + 29, $2::date, 6000,
        cycle, monthly_rent, billing_half_months, $2::date
 FROM leasing_lease WHERE id = $1 RETURNING id`, lease, due)
}

func checkWorkbenchDue(t *testing.T, row apigen.WorkbenchRow, lease, date string, days, rent, deposit int) {
	t.Helper()
	if row.Lease == nil || row.Lease.Id.String() != lease {
		t.Fatalf("got lease %+v, want %s", row.Lease, lease)
	}
	d := row.Due
	if d == nil || d.EarliestDueDate.String() != date || d.OverdueDays != days ||
		d.RentOutstanding != rent || d.DepositOutstanding != deposit {
		t.Errorf("lease %s due = %+v, want %s, %d days, rent %d, deposit %d", lease, d, date, days, rent, deposit)
	}
}

func TestLEASE_046_TaipeiDueDate(t *testing.T) {
	for _, hour := range []int{0, 12} {
		t.Run(strconv.Itoa(hour), func(t *testing.T) {
			tx, s := workbenchServerAt(t, func() time.Time {
				return time.Date(2027, 1, 1, hour, 1, 0, 0, time.FixedZone("Taipei", 8*3600)).UTC()
			})
			add := func(number, date string) string {
				lease := addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, number), -30, 60)
				workbenchRent(t, tx, lease, date)
				return lease
			}
			add("A", "2027-01-02")
			today := add("B", "2027-01-01")
			yesterday := add("C", "2026-12-31")
			page := workbench(t, s, asStaff, "?view=due", 2, "C", "B")
			checkWorkbenchDue(t, page.Items[0], yesterday, "2026-12-31", 1, 6000, 0)
			checkWorkbenchDue(t, page.Items[1], today, "2027-01-01", 0, 6000, 0)
			if row := workbench(t, s, asStaff, "?q=A", 1, "A").Items[0]; row.Due != nil {
				t.Errorf("future charge included: %+v", row.Due)
			}
		})
	}
}

func TestLEASE_046_DueTotalsAcrossViews(t *testing.T) {
	tx, s := workbenchServer(t)
	lease := addWorkbenchLease(t, tx, addRoom(t, tx, inactiveID, "101"), -92, -1)
	charge := workbenchRent(t, tx, lease, "2026-10-01")
	workbenchRent(t, tx, lease, "2026-11-01")
	insertLeaseRow(t, tx, `INSERT INTO leasing_charge (lease_id, kind, due_date, amount)
 VALUES ($1, 'deposit', '2026-10-02', 12000) RETURNING id`, lease)
	handler := addHandler(t, tx, "handler@example.test")
	insertLeaseRow(t, tx, insertPayment, charge, 1500, handler, false)
	for _, query := range []string{"?view=due", "?view=all", "?view=expiring", "?q=101", "?view=due&propertyId=" + inactiveID + "&q=101"} {
		page := workbench(t, s, asStaff, query, 1, "101")
		checkWorkbenchDue(t, page.Items[0], lease, "2026-10-01", 92, 10500, 12000)
	}
	workbench(t, s, asStaff, "?view=due&propertyId="+pendingID+"&q=101", 0)
	workbench(t, s, asStaff, "?view=due&propertyId="+inactiveID+"&q=102", 0)
}

func TestLEASE_046_DueBalancesAfterVoid(t *testing.T) {
	tx, s := workbenchServer(t)
	handler := addHandler(t, tx, "handler@example.test")
	lease := addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "101"), -92, 30)
	paid := workbenchRent(t, tx, lease, "2026-10-01")
	settled := workbenchRent(t, tx, lease, "2026-11-01")
	adjusted := workbenchRent(t, tx, lease, "2026-12-01")
	receipt := insertLeaseRow(t, tx, insertPayment, paid, 6000, handler, false)
	insertLeaseRow(t, tx, insertPayment, settled, 4000, handler, true)
	insertLeaseRow(t, tx, insertAdjustment, adjusted, 6000, 0, handler, time.Now())
	workbench(t, s, asStaff, "?view=due", 0)
	if row := workbench(t, s, asStaff, "", 1, "101").Items[0]; row.Due != nil {
		t.Errorf("unexpected due: %+v", row.Due)
	}
	insertLeaseRow(t, tx, insertVoid, receipt, handler, "duplicate", nil)
	page := workbench(t, s, asStaff, "?view=due", 1, "101")
	checkWorkbenchDue(t, page.Items[0], lease, "2026-10-01", 92, 6000, 0)
}

func TestLEASE_046_DuePagination(t *testing.T) {
	tx, s := workbenchServer(t)
	room := addRoom(t, tx, pendingID, "A2")
	next := addWorkbenchLease(t, tx, room, 0, 30)
	first := addWorkbenchLease(t, tx, room, -31, -1)
	other := addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "A10"), 0, 30)
	for _, lease := range []string{other, next, first} {
		insertLeaseRow(t, tx, `INSERT INTO leasing_charge (lease_id, kind, due_date, amount)
 VALUES ($1, 'deposit', '2027-01-01', 5000) RETURNING id`, lease)
	}
	all := workbench(t, s, asStaff, "?view=all", 2, "A2", "A10")
	checkWorkbenchDue(t, all.Items[0], first, "2027-01-01", 0, 0, 5000)
	for i, want := range []struct{ number, lease string }{
		{"A2", first}, {"A2", next}, {"A10", other},
	} {
		page := workbench(t, s, asStaff, "?view=due&pageSize=1&page="+strconv.Itoa(i+1), 3, want.number)
		checkWorkbenchDue(t, page.Items[0], want.lease, "2027-01-01", 0, 0, 5000)
	}
	workbench(t, s, asStaff, "?view=due&pageSize=1&page=4", 3)
}

func TestLEASE_046_EarliestDueSkipsClearedCharges(t *testing.T) {
	tx, s := workbenchServer(t)
	handler := addHandler(t, tx, "handler@example.test")
	lease := addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "101"), -122, 30)
	paid := workbenchRent(t, tx, lease, "2026-09-01")
	settled := workbenchRent(t, tx, lease, "2026-10-01")
	adjusted := workbenchRent(t, tx, lease, "2026-11-01")
	workbenchRent(t, tx, lease, "2026-12-01")
	insertLeaseRow(t, tx, insertPayment, paid, 6000, handler, false)
	insertLeaseRow(t, tx, insertPayment, settled, 4000, handler, true)
	insertLeaseRow(t, tx, insertAdjustment, adjusted, 6000, 0, handler, "2026-11-01 10:00:00+08")

	other := addWorkbenchLease(t, tx, addRoom(t, tx, pendingID, "102"), -47, 30)
	workbenchRent(t, tx, other, "2026-11-15")

	page := workbench(t, s, asStaff, "?view=due", 2, "102", "101")
	checkWorkbenchDue(t, page.Items[0], other, "2026-11-15", 47, 6000, 0)
	checkWorkbenchDue(t, page.Items[1], lease, "2026-12-01", 31, 6000, 0)
}
