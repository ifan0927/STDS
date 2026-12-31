//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

var (
	unknownReceiptCharge = apigen.FieldError{Code: "leasing.receipt_charge_unknown", Message: "找不到此收款項目，請重新整理", Field: "items[0].chargeId"}
	nothingOutstanding   = apigen.FieldError{Code: "leasing.receipt_nothing_outstanding", Message: "此款項已沒有未收金額", Field: "items[0].amount"}
	exceedsOutstanding   = apigen.FieldError{Code: "leasing.receipt_exceeds_outstanding", Message: "金額超過未收金額，請重新確認", Field: "items[0].amount"}
)

func TestLEASE_044_ReceiptLeaseNotFound(t *testing.T) {
	_, s, _, ids := adjustmentFixture(t)
	_, rec := s.send(createReceipts(unknownID, "absent", "cash", "2026-01-03", receiptItem{ids[0], 1, false}))
	wantVoidProblem(t, rec, 404, apigen.FieldError{Code: "leasing.lease_not_found", Message: "找不到此租約"})
}

func TestLEASE_044_ReceiptChargeUnknown(t *testing.T) {
	tx, s, lease, _ := adjustmentFixture(t)
	other := addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	for _, charge := range []string{unknownID, addRentCharge(t, tx, other)} {
		_, rec := s.send(createReceipts(lease, charge, "cash", "2026-01-01", receiptItem{charge, 1, false}))
		wantRoomError(t, rec, 422, unknownReceiptCharge)
	}
	checkStoredReceipts(t, tx, lease)
	checkStoredReceipts(t, tx, other)
}

func TestLEASE_044_DuplicateCharge(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	_, rec := s.send(createReceipts(lease, "duplicate", "cash", "2026-01-01", receiptItem{ids[0], 1000, false}, receiptItem{ids[0], 500, false}))
	wantRoomError(t, rec, 422, apigen.FieldError{Code: "platform.invalid_request", Message: "請求內容格式不正確", Field: "items[1].chargeId"})
	checkStoredReceipts(t, tx, lease)
}

func TestLEASE_044_NothingOutstanding(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	insertLeaseRow(t, tx, insertPayment, ids[0], 3000, adminID, true)
	_, rec := s.send(createReceipts(lease, "settled", "cash", "2026-01-02", receiptItem{ids[0], 1, false}))
	wantRoomError(t, rec, 409, nothingOutstanding)
	checkBalance(t, tx, ids[0], chargeBalance{5800, 3000, 0, true})
}

func TestLEASE_044_ExceedsOutstanding(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	_, rec := s.send(createReceipts(lease, "over", "cash", "2026-01-01", receiptItem{ids[0], 5801, false}))
	wantRoomError(t, rec, 409, exceedsOutstanding)
	checkStoredReceipts(t, tx, lease)
}

func TestLEASE_044_InvalidSecondReceipt(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	_, rec := s.send(createReceipts(lease, "second", "cash", "2026-01-01", receiptItem{ids[0], 2000, false}, receiptItem{ids[1], 6000, false}))
	want := exceedsOutstanding
	want.Field = "items[1].amount"
	wantRoomError(t, rec, 409, want)
	checkStoredReceipts(t, tx, lease)
}

func TestLEASE_044_CombinedReceiptErrors(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	_, rec := s.send(createReceipts(lease, "combined", "cash", "2026-01-01", receiptItem{ids[0], 5801, false}, receiptItem{unknownID, 1, false}))
	p := decodeProblem(t, rec)
	second := unknownReceiptCharge
	second.Field = "items[1].chargeId"
	if rec.Code != 409 || p.Status != 409 || p.Code != exceedsOutstanding.Code || p.Title != exceedsOutstanding.Message ||
		p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{exceedsOutstanding, second}) {
		t.Errorf("want both errors with the first conflict as the problem: %d %s", rec.Code, rec.Body)
	}
	checkStoredReceipts(t, tx, lease)
}

func TestLEASE_044_ReceiptDateInTaipei(t *testing.T) {
	for _, tc := range []struct {
		name string
		now  time.Time
	}{
		{"LEASE-044 daytime", time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)},
		{"LEASE-044 midnight", time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := receiptFixtureAt(t, func() time.Time { return tc.now })
			lease := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
			details, _ := readDetails(t, s, lease)
			if len(details.Charges) == 0 {
				t.Fatal("missing rent charge")
			}
			item := receiptItem{details.Charges[0].Id.String(), 100, false}
			_, rec := s.send(createReceipts(lease, "tomorrow", "cash", "2026-01-03", item))
			wantRoomError(t, rec, 422, apigen.FieldError{Code: "leasing.receipt_date_in_future", Message: "收款日期不可晚於今天", Field: "receivedDate"})
			checkStoredReceipts(t, tx, lease)
			_, rec = s.send(createReceipts(lease, "today", "cash", "2026-01-02", item))
			if rec.Code != 201 {
				t.Fatalf("today = %d %s", rec.Code, rec.Body)
			}
			checkBalance(t, tx, item.ChargeID, chargeBalance{5800, 100, 5700, false})
		})
	}
}

func TestLEASE_044_AdjustedOutstanding(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	for i, tc := range []struct {
		due, amount int
		want        apigen.FieldError
	}{{5500, 5600, exceedsOutstanding}, {0, 1, nothingOutstanding}} {
		insertLeaseRow(t, tx, insertAdjustment, ids[i], 5800, tc.due, adminID, "2026-01-01 10:00:00+00")
		_, rec := s.send(createReceipts(lease, ids[i], "cash", "2026-01-02", receiptItem{ids[i], tc.amount, false}))
		wantRoomError(t, rec, 409, tc.want)
	}
	checkStoredReceipts(t, tx, lease)
}

type createdReceipt struct {
	ID, ChargeID string
	Amount       int
}

func postReceipts(t *testing.T, s contractServer, request contractRequest, count int) ([]createdReceipt, string) {
	t.Helper()
	req, rec := s.send(request)
	var got struct {
		Receipts       []createdReceipt
		AllowedActions []string
	}
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Receipts) != count ||
		got.AllowedActions == nil || len(got.AllowedActions) != 0 {
		t.Fatalf("want %d receipts and empty actions, got %d %s", count, rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	return got.Receipts, rec.Body.String()
}

func TestLEASE_044_PartialReceiptsAndVoid(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	charge := ids[0]
	first, _ := postReceipts(t, s, createReceipts(lease, "first", "cash", "2026-01-01", receiptItem{charge, 3000, false}), 1)
	checkStoredReceipts(t, tx, lease, storedReceipt{first[0].ID, "rent", 3000, "cash", "2026-01-01", activeID})
	checkBalance(t, tx, charge, chargeBalance{5800, 3000, 2800, false})
	_, rec := s.send(createReceipts(lease, "second", "cash", "2026-01-01", receiptItem{charge, 3000, false}))
	wantRoomError(t, rec, 409, exceedsOutstanding)
	checkBalance(t, tx, charge, chargeBalance{5800, 3000, 2800, false})
	postReceipts(t, s, createReceipts(lease, "remainder", "cash", "2026-01-02", receiptItem{charge, 2800, false}), 1)
	checkBalance(t, tx, charge, chargeBalance{5800, 5800, 0, false})
	_, rec = s.send(voidReceipt(asAdmin, lease, first[0].ID, "誤記"))
	if rec.Code != 200 {
		t.Fatalf("void = %d %s", rec.Code, rec.Body)
	}
	checkBalance(t, tx, charge, chargeBalance{5800, 2800, 3000, false})
}

func threePeriods(t *testing.T) (pgx.Tx, contractServer, string, []receiptItem) {
	t.Helper()
	tx, s, in := receiptFixture(t)
	in.StartDate, in.EndDate = "2026-02-01", "2026-04-30"
	lease := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	details, _ := readDetails(t, s, lease)
	if len(details.Charges) != 3 {
		t.Fatalf("want three periods, got %+v", details.Charges)
	}
	// Submit out of period order so a sorted response cannot pass.
	return tx, s, lease, []receiptItem{
		{details.Charges[2].Id.String(), 1000, false},
		{details.Charges[0].Id.String(), 2000, false},
		{details.Charges[1].Id.String(), 3000, false},
	}
}

func checkReceiptBatch(t *testing.T, tx pgx.Tx, lease string, items []receiptItem, receipts []createdReceipt) {
	t.Helper()
	now := time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)
	for i, item := range items {
		got := receipts[i]
		if got.ID == "" || got.ChargeID != item.ChargeID || got.Amount != item.Amount {
			t.Fatalf("receipt %d = %+v, want %+v with ID", i, got, item)
		}
		var matches bool
		err := tx.QueryRow(t.Context(), `SELECT charge_id=$2 AND amount=$3 AND method='transfer'
			AND received_date='2025-12-31' AND handled_by=$4 AND recorded_at=$5 AND NOT is_settlement
			FROM leasing_receipt WHERE id=$1`, got.ID, item.ChargeID, item.Amount, activeID, now).Scan(&matches)
		if err != nil || !matches {
			t.Errorf("stored receipt %d does not match submission and server clock: %v", i, err)
		}
	}
	var count, audits int
	err := tx.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM leasing_receipt r JOIN leasing_charge c ON c.id=r.charge_id WHERE c.lease_id=$1),
		(SELECT count(*) FROM platform_audit_log WHERE action='leasing.receipt.create'
			AND target_type='lease' AND target_id=$1::uuid::text AND actor_id=$2)`, lease, activeID).Scan(&count, &audits)
	if err != nil || count != len(items) || audits != 1 {
		t.Errorf("receipts = %d, audits = %d, %v, want %d and one", count, audits, err, len(items))
	}
}

func TestLEASE_044_ThreePeriodsAndReplay(t *testing.T) {
	tx, s, lease, items := threePeriods(t)
	request := createReceipts(lease, "batch", "transfer", "2025-12-31", items...)
	receipts, first := postReceipts(t, s, request, 3)
	checkReceiptBatch(t, tx, lease, items, receipts)
	_, again := postReceipts(t, s, request, 3)
	if again != first {
		t.Errorf("replay = %s, want %s", again, first)
	}
	checkReceiptBatch(t, tx, lease, items, receipts)
}

func TestLEASE_044_ThirdReceiptFailureAndRetry(t *testing.T) {
	tx, s, lease, items := threePeriods(t)
	ctx := t.Context()
	// The sequence survives rollback and proves the third insert was reached.
	_, err := tx.Exec(ctx, `CREATE TEMP SEQUENCE receipt_attempt;
		CREATE FUNCTION pg_temp.fail_third_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF nextval('receipt_attempt') = 3 THEN
				RAISE EXCEPTION 'reject third receipt';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER fail_third_receipt BEFORE INSERT ON leasing_receipt
		FOR EACH ROW EXECUTE FUNCTION pg_temp.fail_third_receipt()`)
	if err != nil {
		t.Fatal(err)
	}
	request := createReceipts(lease, "retry-"+lease, "transfer", "2025-12-31", items...)
	_, rec := s.send(request)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Fatalf("third insert failure = %d %s", rec.Code, rec.Body)
	}
	checkStoredReceipts(t, tx, lease)
	var attempts, audits, keys int
	err = tx.QueryRow(ctx, `SELECT last_value,
		(SELECT count(*) FROM platform_audit_log WHERE action='leasing.receipt.create' AND target_id=$1),
		(SELECT count(*) FROM platform_idempotency_key WHERE actor_id=$2 AND key=$3)
		FROM receipt_attempt`, lease, activeID, request.idempotencyKey).Scan(&attempts, &audits, &keys)
	if err != nil || attempts != 3 || audits != 0 || keys != 0 {
		t.Fatalf("attempts = %d, audits = %d, keys = %d, %v, want 3, 0, 0", attempts, audits, keys, err)
	}
	if _, err := tx.Exec(ctx, "DROP TRIGGER fail_third_receipt ON leasing_receipt"); err != nil {
		t.Fatal(err)
	}
	receipts, _ := postReceipts(t, s, request, 3)
	checkReceiptBatch(t, tx, lease, items, receipts)
}

func TestLEASE_044_ReceiptLockOrder(t *testing.T) {
	pool, lease, charge := unpaidJuneCharge(t)
	trace := &leaseTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	s := facilityServer(t, pool, conn)
	_, rec := s.send(createReceipts(lease, "lock-"+lease, "cash", "2025-12-31", receiptItem{charge, 500, false}))
	if rec.Code != 201 {
		t.Fatalf("receipt = %d %s", rec.Code, rec.Body)
	}
	lock := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "from leasing_lease ") && strings.Contains(sql, "for update")
	})
	read := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "leasing_charge_balance")
	})
	write := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "insert into leasing_receipt")
	})
	if lock < 0 || read <= lock || write <= read {
		t.Errorf("want lease lock, separate balance query, then receipt insert: %q", trace.statements)
	}
}
