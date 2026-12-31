//go:build integration

package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

func paidDeposit(t *testing.T) (pgx.Tx, contractServer, string, string) {
	t.Helper()
	tx, s, in := receiptFixture(t)
	lease := createForDetails(t, s, in, receiptDeposit(9300, "transfer", "2026-01-01"))
	return tx, s, lease.Id.String(), lease.Deposit.Receipts[0].Id.String()
}

var alreadyVoided = apigen.FieldError{Code: "leasing.receipt_already_voided", Message: "此筆收款已作廢"}

func wantVoidProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, want apigen.FieldError) {
	t.Helper()
	if want.Field != "" {
		wantRoomError(t, rec, status, want)
		return
	}
	p := decodeProblem(t, rec)
	if rec.Code != status || p.Status != status || p.Code != want.Code || p.Title != want.Message || p.Errors != nil {
		t.Errorf("got %d %s, want %d %s (%s) without field errors", rec.Code, rec.Body, status, want.Code, want.Message)
	}
}

func TestLEASE_041_VoidReceiptErrors(t *testing.T) {
	missing := apigen.FieldError{Code: "leasing.receipt_not_found", Message: "找不到此收款紀錄"}
	for _, tc := range []struct {
		name, reason string
		status       int
		want         apigen.FieldError
	}{
		{"LEASE-041 unknown receipt", "誤記", 404, missing},
		{"LEASE-041 another lease", "誤記", 404, missing},
		{"LEASE-041 already voided", "誤記", 409, alreadyVoided},
		{"LEASE-041 blank reason", " 　", 422, apigen.FieldError{Code: "leasing.void_reason_required", Message: "請填寫作廢原因", Field: "reason"}},
		{"LEASE-041 long reason", strings.Repeat("字", 201), 422, apigen.FieldError{Code: "leasing.void_reason_too_long", Message: "作廢原因最多 200 個字", Field: "reason"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, lease, receipt := paidDeposit(t)
			switch tc.name {
			case "LEASE-041 unknown receipt":
				receipt = unknownID
			case "LEASE-041 another lease":
				lease = addLease(t, tx, addRoom(t, tx, pendingID, "102"))
				addRentCharge(t, tx, lease)
			case "LEASE-041 already voided":
				insertLeaseRow(t, tx, insertVoid, receipt, activeID, "重複", nil)
			}
			req, rec := s.send(voidReceipt(asAdmin, lease, receipt, tc.reason))
			wantVoidProblem(t, rec, tc.status, tc.want)
			loadContract(t).validate(t, req, rec)
		})
	}
}

func TestLEASE_041_VoidDepositBeforeLeaseStarts(t *testing.T) {
	tx, s, lease, receipt := paidDeposit(t)
	snapshot := func() (string, string) {
		t.Helper()
		var row, charge string
		err := tx.QueryRow(t.Context(), "SELECT to_jsonb(r)::text, charge_id FROM leasing_receipt r WHERE id=$1", receipt).Scan(&row, &charge)
		if err != nil {
			t.Fatal(err)
		}
		return row, charge
	}
	before, charge := snapshot()
	reason := strings.Repeat("誤", 200)
	req, rec := s.send(voidReceipt(asAdmin, lease, receipt, "　"+reason+" "))
	var got struct {
		depositReceipt
		ChargeID, VoidedByName, Reason string
		VoidedAt                       time.Time
		AllowedActions                 []string
	}
	now := time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)
	want := depositReceipt{ID: receipt, Amount: 9300, Method: "transfer", ReceivedDate: "2026-01-01", HandlerName: "員工"}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.depositReceipt != want ||
		got.ChargeID != charge || got.VoidedByName != "管理員" || !got.VoidedAt.Equal(now) || got.Reason != reason ||
		got.AllowedActions == nil || len(got.AllowedActions) != 0 {
		t.Fatalf("unexpected void response: %d %s", rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	if after, _ := snapshot(); after != before {
		t.Errorf("receipt changed from %s to %s", before, after)
	}
	var matches bool
	err := tx.QueryRow(t.Context(), `SELECT voided_by=$2 AND voided_at=$3 AND reason=$4 AND canceled_settlement_id IS NULL
		FROM leasing_receipt_void WHERE receipt_id=$1`, receipt, adminID, now, reason).Scan(&matches)
	if err != nil || !matches {
		t.Errorf("wrong void actor, time, reason or settlement: %v", err)
	}
	var audits int
	err = tx.QueryRow(t.Context(), `SELECT count(*) FROM platform_audit_log WHERE action='leasing.receipt.void'
		AND target_type='receipt' AND target_id=$1 AND actor_id=$2`, receipt, adminID).Scan(&audits)
	if err != nil || audits != 1 {
		t.Errorf("matching receipt audits = %d, %v, want one", audits, err)
	}
}

func TestLEASE_035_ViewLeaseExcludesVoidedDeposit(t *testing.T) {
	tx, s, lease, receipt := paidDeposit(t)
	before, _ := readDetails(t, s, lease)
	if before.Deposit.ReceivedAmount != 9300 || len(before.Deposit.Receipts) != 1 || before.Deposit.Receipts[0].Id.String() != receipt {
		t.Fatalf("wrong deposit before void: %+v", before.Deposit)
	}
	insertLeaseRow(t, tx, insertVoid, receipt, adminID, "重複", nil)
	_, body := readDetails(t, s, lease)
	checkReceiptResponse(t, body, leaseDeposit{9300, "2026-01-07"}, depositReceipt{})
}

func TestLEASE_041_VoidOutsideActiveManagement(t *testing.T) {
	for _, tc := range []struct {
		name, end string
		ended     bool
	}{
		{"LEASE-041 expired lease", "2025-12-31", false},
		{"LEASE-041 management ended", "2026-02-28", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := receiptFixture(t)
			in.StartDate, in.EndDate = "2025-12-01", tc.end
			lease := createForDetails(t, s, in, receiptDeposit(9300, "cash", "2025-12-01"))
			if tc.ended {
				propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
			}
			receipt := lease.Deposit.Receipts[0].Id.String()
			_, rec := s.send(voidReceipt(asStaff, lease.Id.String(), receipt, "誤記"))
			var actor string
			err := tx.QueryRow(t.Context(), "SELECT voided_by FROM leasing_receipt_void WHERE receipt_id=$1", receipt).Scan(&actor)
			if rec.Code != 200 || err != nil || actor != activeID {
				t.Errorf("void = %d %s, actor = %s, %v", rec.Code, rec.Body, actor, err)
			}
		})
	}
}

func TestLEASE_040_VoidCancelsSettlement(t *testing.T) {
	for _, tc := range []struct {
		name       string
		settlement bool
		want       chargeBalance
	}{
		{"LEASE-040 earlier payment", false, chargeBalance{5800, 2000, 3800, false}},
		{"LEASE-040 settling payment", true, chargeBalance{5800, 3000, 2800, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := receiptFixture(t)
			lease := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-05-01", "2027-04-30", "monthly", 5800, 2)
			charge := insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-05-01", "2026-05-31", 5800)
			first := insertLeaseRow(t, tx, insertPayment, charge, 3000, activeID, false)
			second := insertLeaseRow(t, tx, insertPayment, charge, 2000, activeID, true)
			checkBalance(t, tx, charge, chargeBalance{5800, 5000, 0, true})
			target := first
			if tc.settlement {
				target = second
			}
			_, rec := s.send(voidReceipt(asAdmin, lease, target, "重複"))
			if rec.Code != 200 {
				t.Fatalf("void = %d %s", rec.Code, rec.Body)
			}
			var canceled string
			err := tx.QueryRow(t.Context(), "SELECT canceled_settlement_id FROM leasing_receipt_void WHERE receipt_id=$1", target).Scan(&canceled)
			if err != nil || canceled != second {
				t.Errorf("canceled = %s, %v, want %s", canceled, err, second)
			}
			checkBalance(t, tx, charge, tc.want)
		})
	}
}

func TestLEASE_041_VoidAuditFailureRollsBack(t *testing.T) {
	tx, s, lease, receipt := paidDeposit(t)
	ctx := t.Context()
	// Only advance the sequence if the audit sees the void. Sequence changes survive rollback.
	_, err := tx.Exec(ctx, `CREATE TEMP SEQUENCE void_audit_attempt;
		CREATE FUNCTION pg_temp.reject_void_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.action = 'leasing.receipt.void' AND EXISTS (
				SELECT FROM leasing_receipt_void WHERE receipt_id::text = NEW.target_id
			) THEN
				PERFORM nextval('void_audit_attempt');
				RAISE EXCEPTION 'reject void audit';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER reject_void_audit BEFORE INSERT ON platform_audit_log
		FOR EACH ROW EXECUTE FUNCTION pg_temp.reject_void_audit()`)
	if err != nil {
		t.Fatal(err)
	}
	_, rec := s.send(voidReceipt(asAdmin, lease, receipt, "重複"))
	var attempted, voided, audited bool
	err = tx.QueryRow(ctx, `SELECT is_called, EXISTS(SELECT FROM leasing_receipt_void WHERE receipt_id=$1),
		EXISTS(SELECT FROM platform_audit_log WHERE target_id=$1::uuid::text) FROM void_audit_attempt`, receipt).Scan(&attempted, &voided, &audited)
	if err != nil || !attempted || voided || audited {
		t.Errorf("audit attempted after void = %t, void retained = %t, audit retained = %t, %v", attempted, voided, audited, err)
	}
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Errorf("audit failure = %d %s, want internal error", rec.Code, rec.Body)
	}
}

func TestLEASE_040_VoidKeepsOtherPeriodSettled(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	first := insertLeaseRow(t, tx, insertPayment, ids[0], 3000, activeID, false)
	insertLeaseRow(t, tx, insertPayment, ids[1], 5000, activeID, true)
	checkBalance(t, tx, ids[1], chargeBalance{5800, 5000, 0, true})
	_, rec := s.send(voidReceipt(asAdmin, lease, first, "誤記"))
	if rec.Code != 200 {
		t.Fatalf("void = %d %s", rec.Code, rec.Body)
	}
	checkBalance(t, tx, ids[0], chargeBalance{5800, 0, 5800, false})
	checkBalance(t, tx, ids[1], chargeBalance{5800, 5000, 0, true})
}

func TestLEASE_041_VoidReceiptReplay(t *testing.T) {
	tx, s, lease, receipt := paidDeposit(t)
	request := voidReceipt(asAdmin, lease, receipt, "誤記")
	_, first := s.send(request)
	_, replay := s.send(request)
	if first.Code != 200 || replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatalf("void = %d %s, replay = %d %s", first.Code, first.Body, replay.Code, replay.Body)
	}
	var voids, audits int
	err := tx.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM leasing_receipt_void WHERE receipt_id=$1),
		(SELECT count(*) FROM platform_audit_log WHERE action='leasing.receipt.void' AND target_id=$1::uuid::text)`,
		receipt).Scan(&voids, &audits)
	if err != nil || voids != 1 || audits != 1 {
		t.Errorf("voids = %d, audits = %d, %v, want one each", voids, audits, err)
	}
}
