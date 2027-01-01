//go:build integration

package server_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	insertLease = `INSERT INTO leasing_lease
		(room_id, tenant_id, start_date, end_date, cycle, monthly_rent, billing_half_months)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`
	insertCharge = `INSERT INTO leasing_charge
		(lease_id, kind, period_start_date, period_end_date, due_date, amount,
		 cycle, monthly_rent, billing_half_months, full_period_start_date)
		SELECT id, $2::text, $3::date, $4, '2026-05-01', $5,
			CASE WHEN $2 = 'rent' THEN cycle END,
			CASE WHEN $2 = 'rent' THEN monthly_rent END,
			CASE WHEN $2 = 'rent' THEN billing_half_months END,
			CASE WHEN $2 = 'rent' THEN coalesce($3, start_date) END
		FROM leasing_lease WHERE id = $1 RETURNING id`
	insertReceipt = `INSERT INTO leasing_receipt
		(charge_id, amount, received_date, method, handled_by, recorded_at)
		VALUES ($1, $2, '2026-05-01', $3, $4, '2026-05-01 10:00:00+00') RETURNING id`
)

func insertLeaseRow(t *testing.T, tx pgx.Tx, query string, args ...any) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(t.Context(), query, args...).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func addLease(t *testing.T, tx pgx.Tx, room string) string {
	t.Helper()
	return insertLeaseRow(t, tx, insertLease, room, inactiveID, "2026-05-01", "2027-04-30", "monthly", 8000, 2)
}

func addRentCharge(t *testing.T, tx pgx.Tx, lease string) string {
	t.Helper()
	return insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-05-01", "2026-05-31", 8000)
}

func addHandler(t *testing.T, tx pgx.Tx, email string) string {
	t.Helper()
	return insertLeaseRow(t, tx, `INSERT INTO platform_user(email, created_at, updated_at)
		VALUES ($1, now(), now()) RETURNING id`, email)
}

// Roll back successful cases too, so each case sees exactly the same fixtures.
func checkLeaseSQL(t *testing.T, tx pgx.Tx, name, code, constraint, query string, args ...any) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		ctx := t.Context()
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = sp.Exec(ctx, query, args...)
		if rollbackErr := sp.Rollback(ctx); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		if code == "" {
			if err != nil {
				t.Errorf("want success, got %v", err)
			}
			return
		}
		wantLeaseError(t, err, code, constraint)
	})
}

func wantLeaseError(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("want SQLSTATE %s from %s, got %#v", code, constraint, err)
	}
}

func TestLEASE_031_LeaseDates(t *testing.T) {
	tx, _ := roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	other := addRoom(t, tx, pendingID, "102")
	addLease(t, tx, room)
	const overlap = "leasing_lease_room_period_excl"
	checkLeaseSQL(t, tx, "different tenant", "23P01", overlap, insertLease,
		room, adminID, "2026-06-01", "2027-05-31", "monthly", 8000, 2)
	for _, tc := range []struct {
		name, room, start, end, code, constraint string
	}{
		{"identical", room, "2026-05-01", "2027-04-30", "23P01", overlap},
		{"shared last day", room, "2027-04-30", "2028-04-29", "23P01", overlap},
		{"new contains old", room, "2026-04-30", "2027-05-01", "23P01", overlap},
		{"old contains new", room, "2026-05-02", "2027-04-29", "23P01", overlap},
		{"next day", room, "2027-05-01", "2028-04-30", "", ""},
		{"different room", other, "2026-05-01", "2027-04-30", "", ""},
		{"one day in the past", other, "2000-01-01", "2000-01-01", "", ""},
		{"reversed", other, "2026-05-03", "2026-05-01", "23514", "leasing_lease_dates_check"},
	} {
		checkLeaseSQL(t, tx, tc.name, tc.code, tc.constraint, insertLease,
			tc.room, inactiveID, tc.start, tc.end, "monthly", 8000, 2)
	}
}

func TestLEASE_020_LeaseBilling(t *testing.T) {
	tx, _ := roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	try := func(name, cycle string, rent, halves int, constraint string) {
		t.Helper()
		code := ""
		if constraint != "" {
			code = "23514"
		}
		checkLeaseSQL(t, tx, name, code, constraint, insertLease,
			room, inactiveID, "2026-05-01", "2027-04-30", cycle, rent, halves)
	}
	const bounds = "leasing_lease_billing_half_months_check"
	for _, tc := range []struct {
		cycle string
		max   int
	}{{"annual", 24}, {"semiannual", 12}, {"quarterly", 6}, {"monthly", 2}} {
		try(tc.cycle+" at limit", tc.cycle, 8000, tc.max, "")
		try(tc.cycle+" over limit", tc.cycle, 8000, tc.max+1, bounds)
		try(tc.cycle+" minimum", tc.cycle, 8000, 1, "")
		try(tc.cycle+" zero", tc.cycle, 8000, 0, bounds)
	}
	try("unknown cycle", "weekly", 8000, 2, "leasing_lease_cycle_check")
	try("zero rent", "monthly", 0, 2, "leasing_lease_monthly_rent_check")
	try("negative rent", "monthly", -2, 2, "leasing_lease_monthly_rent_check")
}

func TestLEASE_021_LeaseWholeYuan(t *testing.T) {
	tx, _ := roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	checkLeaseSQL(t, tx, "odd times odd", "23514", "leasing_lease_whole_yuan_check",
		insertLease, room, inactiveID, "2026-05-01", "2027-04-30", "annual", 8001, 23)
	checkLeaseSQL(t, tx, "odd times even", "", "",
		insertLease, room, inactiveID, "2026-05-01", "2027-04-30", "annual", 8001, 24)
}

func TestLEASE_029_ChargePeriods(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	const start, end = "2026-05-01", "2026-05-31"
	for _, tc := range []struct {
		name, kind string
		start, end any
	}{
		{"rent without start", "rent", nil, end},
		{"rent without end", "rent", start, nil},
		{"rent without dates", "rent", nil, nil},
		{"reversed rent", "rent", end, start},
		{"deposit with start", "deposit", start, nil},
		{"deposit with end", "deposit", nil, end},
		{"deposit with both", "deposit", start, end},
	} {
		checkLeaseSQL(t, tx, tc.name, "23514", "leasing_charge_period_check",
			insertCharge, lease, tc.kind, tc.start, tc.end, 8000)
	}
	checkLeaseSQL(t, tx, "unknown kind", "23514", "leasing_charge_kind_check",
		insertCharge, lease, "other", nil, nil, 8000)
	checkLeaseSQL(t, tx, "one day", "", "", insertCharge, lease, "rent", start, start, 1)
	addRentCharge(t, tx, lease)
	insertLeaseRow(t, tx, insertCharge, lease, "deposit", nil, nil, 16000)
	checkLeaseSQL(t, tx, "shared last day", "23P01", "leasing_charge_rent_period_excl",
		insertCharge, lease, "rent", end, "2026-06-30", 8000)
	checkLeaseSQL(t, tx, "next day", "", "", insertCharge, lease, "rent", "2026-06-01", "2026-06-30", 8000)
	checkLeaseSQL(t, tx, "second deposit", "23505", "leasing_charge_one_deposit_key",
		insertCharge, lease, "deposit", nil, nil, 16000)
	other := addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	addRentCharge(t, tx, other)
	insertLeaseRow(t, tx, insertCharge, other, "deposit", nil, nil, 16000)
}

func TestLEASE_030_ChargeAmount(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	checkLeaseSQL(t, tx, "zero", "", "",
		insertCharge, lease, "rent", "2026-05-01", "2026-05-31", 0)
	checkLeaseSQL(t, tx, "negative", "23514", "leasing_charge_amount_check",
		insertCharge, lease, "deposit", nil, nil, -1)
}

func TestLEASE_031_ReceiptConstraints(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	charge := addRentCharge(t, tx, lease)
	handler := addHandler(t, tx, "handler@example.test")
	checkLeaseSQL(t, tx, "zero", "23514", "leasing_receipt_amount_check", insertReceipt, charge, 0, "cash", handler)
	checkLeaseSQL(t, tx, "negative", "23514", "leasing_receipt_amount_check", insertReceipt, charge, -1, "cash", handler)
	checkLeaseSQL(t, tx, "unknown method", "23514", "leasing_receipt_method_check", insertReceipt, charge, 1, "other", handler)
	checkLeaseSQL(t, tx, "unknown handler", "23503", "leasing_receipt_handled_by_fkey", insertReceipt, charge, 1, "cash", unknownID)
	checkLeaseSQL(t, tx, "transfer", "", "", insertReceipt, charge, 1, "transfer", handler)
}

func TestLEASE_031_ReferencedRows(t *testing.T) {
	tx, _ := roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	lease := addLease(t, tx, room)
	checkLeaseSQL(t, tx, "room", "23503", "leasing_lease_room_id_fkey", "DELETE FROM leasing_room WHERE id = $1", room)
	checkLeaseSQL(t, tx, "tenant", "23503", "leasing_lease_tenant_id_fkey", "DELETE FROM leasing_party WHERE id = $1", inactiveID)
	charge := addRentCharge(t, tx, lease)
	checkLeaseSQL(t, tx, "lease", "23503", "leasing_charge_lease_id_fkey", "DELETE FROM leasing_lease WHERE id = $1", lease)
	handler := addHandler(t, tx, "handler@example.test")
	insertLeaseRow(t, tx, insertReceipt, charge, 8000, "cash", handler)
	checkLeaseSQL(t, tx, "charge", "23503", "leasing_receipt_charge_id_fkey", "DELETE FROM leasing_charge WHERE id = $1", charge)
}
