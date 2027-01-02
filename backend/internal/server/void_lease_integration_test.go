//go:build integration

package server_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

var (
	leaseAlreadyVoided   = apigen.FieldError{Code: "leasing.lease_already_voided", Message: "此租約已作廢"}
	leaseHasRentReceipts = apigen.FieldError{
		Code: "leasing.lease_has_rent_receipts", Message: "此租約已有租金收款，請先作廢收款紀錄，再作廢租約",
	}
)

func requireLeaseVoid(t *testing.T, s contractServer, request contractRequest) {
	t.Helper()
	req, rec := s.send(request)
	if rec.Code != 200 {
		t.Fatalf("void lease = %d %s, want 200", rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
}

func TestLEASE_049_VoidLeaseDeposits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		deposit map[string]any
		paid    bool
	}{
		{"LEASE-049 received deposit", receiptDeposit(9300, "cash", "2026-01-01"), true},
		{"LEASE-049 unpaid deposit", receiptDeposit(9300, "", ""), false},
		{"LEASE-049 no deposit", receiptDeposit(0, "", ""), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := receiptFixture(t)
			lease := createForDetails(t, s, in, tc.deposit)
			id := lease.Id.String()
			before, _ := readDetails(t, s, id)
			if !slices.Equal(before.AllowedActions, []string{voidLeaseAction, adjustRentAction, renewAction}) || len(before.BlockedActions) != 0 {
				t.Errorf("before void: allowed %v, blocked %v", before.AllowedActions, before.BlockedActions)
			}
			requireLeaseVoid(t, s, voidLease(asAdmin, id, "　房號錯誤 "))
			now := time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)
			var matches bool
			err := tx.QueryRow(t.Context(), `SELECT voided_by=$2 AND voided_at=$3 AND void_reason='房號錯誤'
				FROM leasing_lease WHERE id=$1`, id, adminID, now).Scan(&matches)
			if err != nil || !matches {
				t.Errorf("wrong lease void actor, time or reason: %v", err)
			}
			after, _ := readDetails(t, s, id)
			if after.Status != "voided" || after.AllowedActions == nil || len(after.AllowedActions) != 0 ||
				after.BlockedActions == nil || len(after.BlockedActions) != 0 || after.Deposit.ReceivedAmount != 0 {
				t.Errorf("unexpected voided lease: %+v", after)
			}
			if !tc.paid {
				if len(after.Receipts) != 0 {
					t.Errorf("unexpected receipts: %+v", after.Receipts)
				}
				return
			}
			if len(lease.Deposit.Receipts) != 1 || len(after.Receipts) != 1 || after.Receipts[0].Id != lease.Deposit.Receipts[0].Id {
				t.Fatalf("deposit receipts before = %+v, history after = %+v", lease.Deposit.Receipts, after.Receipts)
			}
			err = tx.QueryRow(t.Context(), `SELECT voided_by=$2 AND voided_at=$3 AND reason='房號錯誤'
				FROM leasing_receipt_void WHERE receipt_id=$1`, lease.Deposit.Receipts[0].Id.String(), adminID, now).Scan(&matches)
			if err != nil || !matches {
				t.Errorf("wrong deposit receipt void actor, time or reason: %v", err)
			}
		})
	}

	t.Run("LEASE-049 three deposit receipts with one already voided", func(t *testing.T) {
		now := time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)
		tx, s, in := receiptFixtureAt(t, func() time.Time { return now })
		id := createForDetails(t, s, in, receiptDeposit(9300, "", "")).Id.String()
		var charge string
		err := tx.QueryRow(t.Context(), "SELECT id FROM leasing_charge WHERE lease_id=$1 AND kind='deposit'", id).Scan(&charge)
		if err != nil {
			t.Fatal(err)
		}
		collect := func(key string, amount int) string {
			t.Helper()
			request := createReceipts(id, key, "cash", "2026-01-01", receiptItem{charge, amount, false})
			receipts, _ := postReceipts(t, s, request, 1)
			return receipts[0].ID
		}
		first := collect("first", 2000)
		second := collect("second", 3000)
		third := collect("third", 4300)
		_, rec := s.send(voidReceipt(asStaff, id, second, "誤收"))
		if rec.Code != 200 {
			t.Fatalf("void second receipt = %d %s", rec.Code, rec.Body)
		}
		checkVoid := func(receipt, actor string, at time.Time, reason string) string {
			t.Helper()
			var count int
			var voidID string
			var matches bool
			err := tx.QueryRow(t.Context(), `SELECT count(*) OVER (), id, voided_by=$2 AND voided_at=$3 AND reason=$4
				FROM leasing_receipt_void WHERE receipt_id=$1`, receipt, actor, at, reason).Scan(&count, &voidID, &matches)
			if err != nil || count != 1 || !matches {
				t.Fatalf("receipt %s: voids = %d, actor, time and reason match = %t, %v", receipt, count, matches, err)
			}
			return voidID
		}
		earlier := now
		original := checkVoid(second, activeID, earlier, "誤收")

		now = now.Add(time.Hour)
		requireLeaseVoid(t, s, voidLease(asAdmin, id, "房號錯誤"))
		var matches bool
		err = tx.QueryRow(t.Context(), `SELECT voided_by=$2 AND voided_at=$3 AND void_reason='房號錯誤'
			FROM leasing_lease WHERE id=$1`, id, adminID, now).Scan(&matches)
		if err != nil || !matches {
			t.Errorf("wrong lease void actor, time or reason: %v", err)
		}
		checkVoid(first, adminID, now, "房號錯誤")
		checkVoid(third, adminID, now, "房號錯誤")
		if checkVoid(second, activeID, earlier, "誤收") != original {
			t.Error("the earlier receipt void was replaced")
		}
	})
}

func TestLEASE_049_VoidLeaseAfterRentReceiptVoid(t *testing.T) {
	tx, s, id, charges := adjustmentFixture(t)
	receipt := insertLeaseRow(t, tx, insertPayment, charges[1], 1000, activeID, false)
	blocked := apigen.BlockedAction{Action: voidLeaseAction, Reason: leaseHasRentReceipts.Message}
	before, _ := readDetails(t, s, id)
	if !slices.Equal(before.AllowedActions, []string{adjustRentAction, renewAction}) || !slices.Equal(before.BlockedActions, []apigen.BlockedAction{blocked}) {
		t.Errorf("with rent: allowed %v, blocked %v", before.AllowedActions, before.BlockedActions)
	}
	request := voidLease(asStaff, id, "誤建")
	_, rec := s.send(request)
	wantVoidProblem(t, rec, 409, leaseHasRentReceipts)
	checkBalance(t, tx, charges[1], chargeBalance{5800, 1000, 4800, false})

	_, rec = s.send(voidReceipt(asAdmin, id, receipt, "誤收"))
	if rec.Code != 200 {
		t.Fatalf("void receipt = %d %s", rec.Code, rec.Body)
	}
	after, _ := readDetails(t, s, id)
	if !slices.Equal(after.AllowedActions, []string{voidLeaseAction, adjustRentAction, renewAction}) || len(after.BlockedActions) != 0 {
		t.Errorf("after receipt void: allowed %v, blocked %v", after.AllowedActions, after.BlockedActions)
	}
	// A business refusal retires the first key (ADR 0037).
	request.idempotencyKey = "after-rent-void"
	requireLeaseVoid(t, s, request)
	got, _ := readDetails(t, s, id)
	if got.Status != "voided" {
		t.Errorf("status = %s, want voided", got.Status)
	}
}

func TestLEASE_049_VoidLeaseReleasesRoom(t *testing.T) {
	_, s, in := receiptFixture(t)
	in.StartDate = "2026-01-01"
	lease := createForDetails(t, s, in, receiptDeposit(0, "", ""))
	workbench(t, s, asStaff, "?view=vacant", 0)
	requireLeaseVoid(t, s, voidLease(asStaff, lease.Id.String(), "誤建"))
	row := workbench(t, s, asStaff, "?view=vacant", 1, "101").Items[0]
	if row.Room.Id != lease.RoomId || row.Lease != nil || row.Due != nil {
		t.Errorf("expected the vacant room, got %+v", row)
	}
	replacement := postLease(t, s, in, asStaff, "replacement")
	if replacement.ID == lease.Id.String() {
		t.Error("expected a new lease for the same period")
	}
}

func TestLEASE_049_VoidLeaseErrors(t *testing.T) {
	required := apigen.FieldError{Field: "reason", Code: "leasing.void_reason_required", Message: "請填寫作廢原因"}
	tooLong := apigen.FieldError{Field: "reason", Code: "leasing.void_reason_too_long", Message: "作廢原因最多 200 個字"}
	missing := apigen.FieldError{Code: "leasing.lease_not_found", Message: "找不到此租約"}
	for _, tc := range []struct {
		name, reason string
		status       int
		want         apigen.FieldError
	}{
		{"LEASE-049 empty reason", "", 422, required},
		{"LEASE-049 whitespace only", " 　\t\n", 422, required},
		{"LEASE-049 201 characters", strings.Repeat("錯", 201), 422, tooLong},
		{"LEASE-049 already voided", "重複", 409, leaseAlreadyVoided},
		{"LEASE-049 missing before reason", "", 404, missing},
		{"LEASE-049 already voided before rent", "重複", 409, leaseAlreadyVoided},
		{"LEASE-049 rent before reason", "", 409, leaseHasRentReceipts},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, id, charges := adjustmentFixture(t)
			switch tc.name {
			case "LEASE-049 missing before reason":
				id = unknownID
			case "LEASE-049 already voided":
				markLeaseVoided(t, tx, id, activeID, "2026-01-01T02:00:00Z", "誤建")
			case "LEASE-049 already voided before rent":
				insertLeaseRow(t, tx, insertPayment, charges[0], 1000, activeID, false)
				markLeaseVoided(t, tx, id, activeID, "2026-01-01T02:00:00Z", "誤建")
			case "LEASE-049 rent before reason":
				insertLeaseRow(t, tx, insertPayment, charges[0], 1000, activeID, false)
			}
			before := leaseSnapshot(t, tx, "leasing_lease")
			_, rec := s.send(voidLease(asAdmin, id, tc.reason))
			wantVoidProblem(t, rec, tc.status, tc.want)
			if leaseSnapshot(t, tx, "leasing_lease") != before {
				t.Error("refusal changed the lease")
			}
		})
	}
}

func TestLEASE_049_VoidLeaseReasonLimit(t *testing.T) {
	tx, s, id, _ := paidDeposit(t)
	reason := strings.Repeat("錯", 200)
	requireLeaseVoid(t, s, voidLease(asStaff, id, "　"+reason+" "))
	var got string
	err := tx.QueryRow(t.Context(), "SELECT void_reason FROM leasing_lease WHERE id=$1", id).Scan(&got)
	if err != nil || got != reason {
		t.Errorf("stored reason = %q, %v, want 200 characters after trimming", got, err)
	}
}

func TestLEASE_049_VoidLeaseReplay(t *testing.T) {
	tx, s, id, receipt := paidDeposit(t)
	request := voidLease(asAdmin, id, "誤建")
	before := leaseAuditStart(t, tx)
	_, first := s.send(request)
	_, replay := s.send(request)
	if first.Code != 200 || replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatalf("void = %d %s, replay = %d %s", first.Code, first.Body, replay.Code, replay.Body)
	}
	var total, matching, voids int
	err := tx.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE actor_id=$1 AND action='leasing.lease.void'
		AND target_type='lease' AND target_id=$2),
		(SELECT count(*) FROM leasing_receipt_void WHERE receipt_id=$3)
		FROM platform_audit_log WHERE id > $4`, adminID, id, receipt, before).Scan(&total, &matching, &voids)
	if err != nil || total != 1 || matching != 1 || voids != 1 {
		t.Errorf("audits = %d, matching = %d, deposit voids = %d, %v, want one each", total, matching, voids, err)
	}
}

func TestLEASE_049_VoidLeaseAuditFailureRollsBack(t *testing.T) {
	tx, s, id, _ := paidDeposit(t)
	ctx := t.Context()
	// A sequence survives rollback. Advance it only after both voids are visible.
	_, err := tx.Exec(ctx, `CREATE TEMP SEQUENCE lease_void_attempt;
		CREATE FUNCTION pg_temp.reject_lease_void_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.action = 'leasing.lease.void' AND EXISTS (
				SELECT FROM leasing_lease l
				JOIN leasing_charge c ON c.lease_id=l.id AND c.kind='deposit'
				JOIN leasing_receipt r ON r.charge_id=c.id
				JOIN leasing_receipt_void v ON v.receipt_id=r.id
				WHERE l.id::text=NEW.target_id AND l.voided_at IS NOT NULL
			) THEN
				PERFORM nextval('lease_void_attempt');
				RAISE EXCEPTION 'reject lease void audit';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER reject_lease_void_audit BEFORE INSERT ON platform_audit_log
		FOR EACH ROW EXECUTE FUNCTION pg_temp.reject_lease_void_audit()`)
	if err != nil {
		t.Fatal(err)
	}
	before := make(map[string]string)
	for _, table := range []string{"leasing_lease", "leasing_charge", "leasing_receipt", "leasing_receipt_void", "platform_audit_log"} {
		before[table] = leaseSnapshot(t, tx, table)
	}
	request := voidLease(asStaff, id, "誤建")
	_, rec := s.send(request)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Errorf("void lease = %d %s, want internal error", rec.Code, rec.Body)
	}
	var attempted, saved bool
	err = tx.QueryRow(ctx, `SELECT is_called, EXISTS(SELECT FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2) FROM lease_void_attempt`, activeID, request.idempotencyKey).Scan(&attempted, &saved)
	if err != nil || !attempted || saved {
		t.Errorf("audit attempted after both voids = %t, key retained = %t, %v", attempted, saved, err)
	}
	for table, snapshot := range before {
		if leaseSnapshot(t, tx, table) != snapshot {
			t.Errorf("%s changed after rollback", table)
		}
	}
}
