//go:build integration

package server_test

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

var outdatedRent = apigen.FieldError{
	Code: "leasing.lease_change_outdated", Message: "租約資料已變更，請重新確認變更前後對照",
}

// Business refusals may retire the idempotency key (ADR 0037).
func expectRentUnchanged(t *testing.T, tx pgx.Tx) func() {
	t.Helper()
	prices := roomPrices(t, tx)
	before := make(map[string]string)
	for _, table := range []string{"leasing_lease", "leasing_lease_change", "leasing_charge", "leasing_charge_adjustment",
		"leasing_receipt", "leasing_receipt_void", "leasing_property", "leasing_room", "platform_audit_log"} {
		before[table] = leaseSnapshot(t, tx, table)
	}
	return func() {
		t.Helper()
		if roomPrices(t, tx) != prices {
			t.Error("room prices changed")
		}
		for table, snapshot := range before {
			if leaseSnapshot(t, tx, table) != snapshot {
				t.Errorf("%s changed on failure", table)
			}
		}
	}
}

func TestLEASE_047_OutdatedRentPreview(t *testing.T) {
	for _, event := range []string{"receipt", "adjust charge", "void receipt", "end management", "next lease start"} {
		t.Run("LEASE-047 "+event, func(t *testing.T) {
			tx, s, id, ids := adjustmentFixture(t)
			details, _ := readDetails(t, s, id)
			room := details.Room.Id.String()
			var receipt string
			if event == "void receipt" {
				receipt = insertLeaseRow(t, tx, insertPayment, ids[0], 1000, activeID, false)
			}
			if event == "next lease start" {
				addLease(t, tx, room) // May 1 until the following April.
			}
			// February stays selectable and its new amount does not change.
			request := adjustmentPreview(asStaff, id, ids[1], 6000)
			token := readPreview(t, s, request).PreviewToken
			switch event {
			case "receipt":
				insertLeaseRow(t, tx, insertPayment, ids[0], 1000, activeID, false)
			case "adjust charge":
				insertLeaseRow(t, tx, insertAdjustment, ids[0], 5800, 5500, adminID, "2026-01-01T00:00:00Z")
			case "void receipt":
				insertLeaseRow(t, tx, insertVoid, receipt, adminID, "誤收", nil)
			case "end management":
				propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
			case "next lease start":
				insertLeaseRow(t, tx, insertLease, room, inactiveID, "2026-04-01", "2026-04-30", "monthly", 5800, 2)
			}
			if readPreview(t, s, request).PreviewToken == token {
				t.Errorf("preview token unchanged after %s", event)
			}
			defer expectRentUnchanged(t, tx)()
			req, rec := s.send(adjustRent(asStaff, id, ids[1], 6000, token))
			wantVoidProblem(t, rec, 409, outdatedRent)
			loadContract(t).validate(t, req, rec)
		})
	}
}

func TestLEASE_047_AdjustRentErrorOrder(t *testing.T) {
	tx, s, in := receiptFixture(t)
	in.Cycle, in.BillingHalfMonths = "semiannual", 11
	in.StartDate, in.EndDate = "2026-01-01", "2026-07-01"
	id := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	details, _ := readDetails(t, s, id)
	first, last := details.Charges[0].Id.String(), details.Charges[1].Id.String()
	token := readPreview(t, s, adjustmentPreview(asStaff, id, first, 6000)).PreviewToken
	insertLeaseRow(t, tx, insertPayment, first, 500, activeID, false)
	voided := addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	addRentCharge(t, tx, voided)
	markLeaseVoided(t, tx, voided, activeID, "2026-01-02T01:00:00Z", "誤建")
	for _, tc := range []struct {
		name, lease, charge string
		rent, status        int
		want                apigen.FieldError
	}{
		{"LEASE-047 missing before unavailable", unknownID, unknownID, 5801, 404,
			apigen.FieldError{Code: "leasing.lease_not_found", Message: "找不到此租約"}},
		{"LEASE-047 voided before unavailable", voided, unknownID, 5801, 409, leaseAlreadyVoided},
		{"LEASE-047 unknown before fractional", id, unknownID, 5801, 409, unavailablePeriod},
		{"LEASE-047 paid before fractional", id, first, 5801, 409, unavailablePeriod},
		{"LEASE-047 paid before token", id, first, 6000, 409, unavailablePeriod},
		{"LEASE-047 fractional before token", id, last, 5801, 422,
			apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_due_not_whole", Message: "每期應繳必須是整數元，請調整月租金"}},
		{"LEASE-047 zero before token", id, last, 10, 422,
			apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_due_zero", Message: "月租金太低，有一期的應繳是 0 元，請調整月租金"}},
		{"LEASE-047 unchanged before token", id, last, 5800, 422,
			apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_rent_unchanged", Message: "月租金沒有變更"}},
		{"LEASE-047 token last", id, last, 6000, 409, outdatedRent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := adjustRent(asStaff, tc.lease, tc.charge, tc.rent, token)
			request.idempotencyKey = t.Name()
			defer expectRentUnchanged(t, tx)()
			req, rec := s.send(request)
			wantVoidProblem(t, rec, tc.status, tc.want)
			loadContract(t).validate(t, req, rec)
		})
	}
}

func TestLEASE_047_AdjustRentRollback(t *testing.T) {
	tx, s, id, ids := adjustmentFixture(t)
	token := readPreview(t, s, adjustmentPreview(asStaff, id, ids[0], 6000)).PreviewToken
	request := adjustRent(asStaff, id, ids[0], 6000, token)
	// The sequence survives rollback. Fail only after a change, both markers
	// and a replacement are visible, before the second replacement completes.
	_, err := tx.Exec(t.Context(), `CREATE TEMP SEQUENCE rent_attempt;
		CREATE FUNCTION pg_temp.reject_second_rent() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF (SELECT count(*) FROM leasing_charge c JOIN leasing_lease_change ch
				ON ch.id=c.superseded_by_change_id WHERE c.lease_id=NEW.lease_id) = 2
				AND (SELECT count(*) FROM leasing_charge WHERE lease_id=NEW.lease_id AND kind='rent'
					AND superseded_by_change_id IS NULL AND monthly_rent=6000) = 1 THEN
				PERFORM nextval('rent_attempt');
				RAISE EXCEPTION 'reject second replacement';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER reject_second_rent BEFORE INSERT ON leasing_charge
		FOR EACH ROW EXECUTE FUNCTION pg_temp.reject_second_rent()`)
	if err != nil {
		t.Fatal(err)
	}
	defer expectRentUnchanged(t, tx)()
	_, rec := s.send(request)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Errorf("save = %d %s, want internal error", rec.Code, rec.Body)
	}
	var attempted, saved bool
	err = tx.QueryRow(t.Context(), `SELECT is_called, EXISTS(SELECT FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2) FROM rent_attempt`, activeID, request.idempotencyKey).Scan(&attempted, &saved)
	if err != nil || !attempted || saved {
		t.Errorf("reached second insert = %t, key retained = %t, %v", attempted, saved, err)
	}
}
