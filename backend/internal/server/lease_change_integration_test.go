//go:build integration

package server_test

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

const insertLeaseChange = `INSERT INTO leasing_lease_change
	(lease_id, kind, effective_period_start_date, previous_end_date, new_end_date,
	 previous_monthly_rent, new_monthly_rent, changed_by, changed_at)
	SELECT l.id, $2::text, c.period_start_date, l.end_date,
		CASE WHEN $2 = 'renewal' THEN l.end_date + 30 ELSE l.end_date END,
		l.monthly_rent, l.monthly_rent + 200, $3, now()
	FROM leasing_charge c JOIN leasing_lease l ON l.id = c.lease_id
	WHERE c.id = $1 RETURNING id::text`

func TestLEASE_031_LeaseChangeAppendOnly(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	addHandler(t, tx, "other@example.test")
	addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	insertLeaseRow(t, tx, insertLeaseChange, charge, "rent", handler)
	checkLeaseSQL(t, tx, "renewal", "", "", insertLeaseChange, charge, "renewal", handler)
	checkLeaseSQL(t, tx, "invalid kind", "23514", "leasing_lease_change_kind_check",
		insertLeaseChange, charge, "other", handler)
	checkLeaseTrigger(t, tx, "leasing_lease_change", "leasing_lease_change_append_only", map[string]string{
		"id":                          "DEFAULT",
		"lease_id":                    "(SELECT id FROM leasing_lease WHERE id <> leasing_lease_change.lease_id)",
		"kind":                        "'renewal'",
		"effective_period_start_date": "effective_period_start_date + 1",
		"previous_end_date":           "previous_end_date - 1",
		"new_end_date":                "new_end_date + 1",
		"previous_monthly_rent":       "5600",
		"new_monthly_rent":            "6200",
		"changed_by":                  "(SELECT id FROM platform_user WHERE email = 'other@example.test')",
		"changed_at":                  "changed_at + interval '1 minute'",
		"source_system":               "'sample'",
		"legacy_id":                   "'42'",
	}, "DELETE FROM")
	// Include referencing charges so the foreign key cannot mask a missing trigger.
	checkLeaseSQL(t, tx, "truncate", "P0001", "leasing_lease_change_append_only",
		"TRUNCATE leasing_lease_change CASCADE")
}

const markSuperseded = "UPDATE leasing_charge SET superseded_by_change_id = $2 WHERE id = $1"

func supersedeCharge(t *testing.T, tx pgx.Tx, charge, change string) {
	t.Helper()
	// Compare the entire stored row, including the original amount and dates.
	var before, after, markedBy string
	const snapshot = `SELECT (to_jsonb(c) - 'superseded_by_change_id')::text FROM leasing_charge c WHERE id=$1`
	if err := tx.QueryRow(t.Context(), snapshot, charge).Scan(&before); err != nil {
		t.Fatal(err)
	}
	tag, err := tx.Exec(t.Context(), markSuperseded, charge, change)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("supersede charge: %v, %v", tag, err)
	}
	err = tx.QueryRow(t.Context(), `SELECT (to_jsonb(c) - 'superseded_by_change_id')::text,
		superseded_by_change_id::text FROM leasing_charge c WHERE id=$1`, charge).Scan(&after, &markedBy)
	if err != nil || markedBy != change || after != before {
		t.Fatalf("before %s, after %s, marked by %s, want %s, err=%v", before, after, markedBy, change, err)
	}
}

func TestLEASE_031_SupersedeOnce(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	change := insertLeaseRow(t, tx, insertLeaseChange, charge, "rent", handler)
	other := insertLeaseRow(t, tx, insertLeaseChange, charge, "renewal", handler)
	addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	for _, assignment := range []string{
		"kind = 'deposit'", "lease_id = (SELECT id FROM leasing_lease WHERE id <> leasing_charge.lease_id)",
		"amount = amount + 1", "period_start_date = period_start_date + 1",
		"period_end_date = period_end_date - 1", "due_date = due_date + 1",
		"cycle = 'quarterly'", "monthly_rent = 6000", "billing_half_months = 1",
		"full_period_start_date = full_period_start_date - 1",
		"source_system = 'sample'", "legacy_id = '42'", "id = gen_random_uuid()",
	} {
		checkLeaseSQL(t, tx, assignment, "P0001", "leasing_charge_no_update",
			"UPDATE leasing_charge SET superseded_by_change_id = $2, "+assignment+" WHERE id = $1", charge, change)
	}
	unknownID := insertLeaseRow(t, tx, "SELECT gen_random_uuid()::text")
	checkLeaseSQL(t, tx, "unknown change", "23503", "leasing_charge_superseded_by_change_id_fkey", markSuperseded, charge, unknownID)
	supersedeCharge(t, tx, charge, change)
	checkLeaseSQL(t, tx, "undo", "P0001", "leasing_charge_no_update", markSuperseded, charge, nil)
	checkLeaseSQL(t, tx, "repeat", "P0001", "leasing_charge_no_update", markSuperseded, charge, change)
	checkLeaseSQL(t, tx, "replace", "P0001", "leasing_charge_no_update", markSuperseded, charge, other)
}

func TestLEASE_041_SupersedeAfterAllVoids(t *testing.T) {
	tx, charge, handler := balanceFixture(t)
	change := insertLeaseRow(t, tx, insertLeaseChange, charge, "rent", handler)
	first := insertLeaseRow(t, tx, insertReceipt, charge, 1000, "cash", handler)
	second := insertLeaseRow(t, tx, insertReceipt, charge, 500, "transfer", handler)
	checkLeaseSQL(t, tx, "paid in part", "P0001", "leasing_charge_no_update", markSuperseded, charge, change)
	insertLeaseRow(t, tx, insertVoid, first, handler, "duplicate", nil)
	checkLeaseSQL(t, tx, "one still active", "P0001", "leasing_charge_no_update", markSuperseded, charge, change)
	insertLeaseRow(t, tx, insertVoid, second, handler, "wrong amount", nil)
	receipts := leaseSnapshot(t, tx, "leasing_receipt")
	voids := leaseSnapshot(t, tx, "leasing_receipt_void")
	supersedeCharge(t, tx, charge, change)
	if leaseSnapshot(t, tx, "leasing_receipt") != receipts || leaseSnapshot(t, tx, "leasing_receipt_void") != voids {
		t.Error("superseding a charge changed its receipt history")
	}
}

func TestLEASE_041_SupersedeChecksEachCharge(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	first := addRentCharge(t, tx, lease)
	second := insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-06-01", "2026-06-30", 8000)
	handler := addHandler(t, tx, "handler@example.test")
	change := insertLeaseRow(t, tx, insertLeaseChange, first, "rent", handler)
	insertLeaseRow(t, tx, insertReceipt, second, 500, "cash", handler)
	before := leaseSnapshot(t, tx, "leasing_charge")
	err := pgx.BeginFunc(t.Context(), tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(t.Context(), "UPDATE leasing_charge SET superseded_by_change_id=$2 WHERE lease_id=$1", lease, change)
		return err
	})
	wantLeaseError(t, err, "P0001", "leasing_charge_no_update")
	if leaseSnapshot(t, tx, "leasing_charge") != before {
		t.Error("the rejected statement changed some charges")
	}
	// Payment on the next charge must not lock this one.
	supersedeCharge(t, tx, first, change)
}

func TestLEASE_031_ActiveChargeOverlap(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	charge := addRentCharge(t, tx, lease)
	handler := addHandler(t, tx, "handler@example.test")
	change := insertLeaseRow(t, tx, insertLeaseChange, charge, "rent", handler)
	const start, end = "2026-05-01", "2026-05-31"
	checkLeaseSQL(t, tx, "before", "23P01", "leasing_charge_rent_period_excl",
		insertCharge, lease, "rent", start, end, 8200)
	supersedeCharge(t, tx, charge, change)
	replacement := insertLeaseRow(t, tx, insertCharge, lease, "rent", start, end, 8200)
	checkLeaseSQL(t, tx, "replacement shares last day", "23P01", "leasing_charge_rent_period_excl",
		insertCharge, lease, "rent", end, "2026-06-30", 8200)
	var oldRows, currentRows int
	err := tx.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE c.id=$1 AND b.charge_id IS NULL),
		count(*) FILTER (WHERE c.id=$2 AND b.amount_due=8200)
		FROM leasing_charge c LEFT JOIN leasing_charge_balance b ON b.charge_id=c.id
		WHERE c.lease_id=$3`, charge, replacement, lease).Scan(&oldRows, &currentRows)
	if err != nil || oldRows != 1 || currentRows != 1 {
		t.Errorf("retained without balance=%d, current with balance=%d, err=%v", oldRows, currentRows, err)
	}
}

func TestLEASE_031_SupersededChargePaths(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	old := ids[0]
	change := insertLeaseRow(t, tx, insertLeaseChange, old, "rent", adminID)
	supersedeCharge(t, tx, old, change)
	current := insertLeaseRow(t, tx, `INSERT INTO leasing_charge
		(lease_id, kind, period_start_date, period_end_date, due_date, amount,
		 cycle, monthly_rent, billing_half_months, full_period_start_date)
		VALUES ($1, 'rent', '2026-01-01', '2026-01-31', '2026-01-01', 6000,
		 'monthly', 6000, 2, '2026-01-01') RETURNING id`, lease)
	t.Run("LEASE-031 due", func(t *testing.T) {
		page := workbench(t, s, asStaff, "?view=due", 1, "101")
		checkWorkbenchDue(t, page.Items[0], lease, "2026-01-01", 1, 6000, 9300)
	})
	t.Run("LEASE-031 details", func(t *testing.T) {
		got, body := readDetails(t, s, lease)
		if len(got.Charges) != 3 || got.Charges[0].Id.String() != current ||
			got.Charges[1].Id.String() != ids[1] || got.Charges[2].Id.String() != ids[2] ||
			len(got.RentCharges) != 2 || got.RentCharges[0].AmountDue != 6000 || got.RentTotalAmount != 11800 {
			t.Errorf("wrong active charges: %s", body)
		}
	})
	t.Run("LEASE-031 receipt", func(t *testing.T) {
		req, rec := s.send(createReceipts(lease, old, "cash", "2026-01-01", receiptItem{old, 1, false}))
		loadContract(t).validate(t, req, rec)
		wantRoomError(t, rec, 422, unknownReceiptCharge)
		checkStoredReceipts(t, tx, lease)
	})
	t.Run("LEASE-031 adjustment", func(t *testing.T) {
		before := leaseSnapshot(t, tx, "leasing_charge_adjustment")
		req, rec := s.send(adjustCharge(asStaff, lease, old, 5500))
		loadContract(t).validate(t, req, rec)
		wantVoidProblem(t, rec, 404, apigen.FieldError{Code: "leasing.charge_not_found", Message: "找不到此收款項目"})
		if leaseSnapshot(t, tx, "leasing_charge_adjustment") != before {
			t.Error("adjustment written for a superseded charge")
		}
	})
}

func TestLEASE_030_ChargeTermsByKind(t *testing.T) {
	tx, _ := roomTestServer(t)
	lease := addLease(t, tx, addRoom(t, tx, pendingID, "101"))
	const query = `INSERT INTO leasing_charge
		(lease_id, kind, period_start_date, period_end_date, due_date, amount,
		 cycle, monthly_rent, billing_half_months, full_period_start_date)
		VALUES ($1, $2, $3, $4, '2026-05-01', 8000, $5, $6, $7, $8)`
	const start, end = "2026-05-01", "2026-05-31"
	checkLeaseSQL(t, tx, "negative rent", "23514", "leasing_charge_amount_check",
		insertCharge, lease, "rent", start, end, -1)
	terms := []any{"monthly", 8000, 2, start}
	for i, column := range []string{"cycle", "monthly_rent", "billing_half_months", "full_period_start_date"} {
		rent := append([]any{lease, "rent", start, end}, terms...)
		rent[4+i] = nil
		deposit := []any{lease, "deposit", nil, nil, nil, nil, nil, nil}
		deposit[4+i] = terms[i]
		checkLeaseSQL(t, tx, "rent missing "+column, "23514", "leasing_charge_terms_check", query, rent...)
		checkLeaseSQL(t, tx, "deposit with "+column, "23514", "leasing_charge_terms_check", query, deposit...)
	}
	charge := addRentCharge(t, tx, lease)
	change := insertLeaseRow(t, tx, insertLeaseChange, charge, "rent", addHandler(t, tx, "handler@example.test"))
	deposit := insertLeaseRow(t, tx, insertCharge, lease, "deposit", nil, nil, 16000)
	checkLeaseSQL(t, tx, "supersede deposit", "P0001", "leasing_charge_no_update", markSuperseded, deposit, change)
}

func TestLEASE_030_CreateLeaseChargeTerms(t *testing.T) {
	tx, s, in := leaseFixture(t)
	in.Cycle, in.BillingHalfMonths, in.EndDate = "semiannual", 11, "2026-08-20"
	lease := createForDetails(t, s, in, receiptDeposit(9300, "", ""))
	var rents, deposits int
	err := tx.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE kind='rent'
			AND cycle='semiannual' AND monthly_rent=5800 AND billing_half_months=11
			AND full_period_start_date=period_start_date),
		count(*) FILTER (WHERE kind='deposit' AND cycle IS NULL AND monthly_rent IS NULL
			AND billing_half_months IS NULL AND full_period_start_date IS NULL)
		FROM leasing_charge WHERE lease_id=$1 AND superseded_by_change_id IS NULL`,
		lease.Id.String()).Scan(&rents, &deposits)
	if err != nil || rents != 2 || deposits != 1 {
		t.Errorf("charges with correct terms: rent=%d, deposit=%d, err=%v", rents, deposits, err)
	}
}

func TestLEASE_030_CreateLeaseRejectsZeroRent(t *testing.T) {
	tx, s, in := leaseFixture(t)
	in.MonthlyRent = 0
	req, rec := s.send(in.request(asStaff, "zero-rent"))
	loadContract(t).validate(t, req, rec)
	wantRoomError(t, rec, 422, apigen.FieldError{
		Field: "monthlyRent", Code: "platform.invalid_request", Message: "請求內容格式不正確",
	})
	checkLeaseCounts(t, tx, in.RoomID, 0, 0)
}
