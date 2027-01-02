//go:build integration

package server_test

import (
	"encoding/json"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

func TestLEASE_049_VoidLeaseResponse(t *testing.T) {
	now := time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC)
	tx, s, in := receiptFixtureAt(t, func() time.Time { return now })
	lease := createForDetails(t, s, in, receiptDeposit(9300, "cash", "2026-01-01"))
	now = now.Add(time.Hour + 123456789*time.Nanosecond)
	req, rec := s.send(voidLease(asAdmin, lease.Id.String(), "　房號錯誤 "))
	loadContract(t).validate(t, req, rec)
	var got apigen.LeaseVoid
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("void lease = %d %s", rec.Code, rec.Body)
	}
	var stored time.Time
	err := tx.QueryRow(t.Context(), "SELECT voided_at FROM leasing_lease WHERE id=$1", lease.Id.String()).Scan(&stored)
	if err != nil {
		t.Fatal(err)
	}
	if got.Id != lease.Id || got.VoidedByName != "管理員" || got.Reason != "房號錯誤" || !got.VoidedAt.Equal(stored) {
		t.Errorf("void response = %s, want lease %s voided by 管理員 at %s for 房號錯誤", rec.Body, lease.Id, stored)
	}
}

func TestLEASE_040_VoidLeaseCancelsDepositSettlement(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	request := createReceipts(lease, "settle-deposit", "cash", "2026-01-01", receiptItem{ids[2], 5000, true})
	receipts, _ := postReceipts(t, s, request, 1)
	before, _ := readDetails(t, s, lease)
	if before.Deposit.Amount != 9300 || before.Deposit.ReceivedAmount != 5000 || len(before.Charges) != 3 ||
		before.Charges[2].Kind != "deposit" || before.Charges[2].Status != "settled" || before.Charges[2].OutstandingAmount != 0 {
		t.Fatalf("expected a partially paid, settled deposit: %+v", before)
	}

	requireLeaseVoid(t, s, voidLease(asAdmin, lease, "誤建"))
	var canceled string
	var matches bool
	err := tx.QueryRow(t.Context(), `SELECT v.canceled_settlement_id,
		v.voided_by=l.voided_by AND v.voided_at=l.voided_at AND v.reason=l.void_reason
		FROM leasing_receipt_void v
		JOIN leasing_receipt r ON r.id=v.receipt_id
		JOIN leasing_charge c ON c.id=r.charge_id
		JOIN leasing_lease l ON l.id=c.lease_id
		WHERE l.id=$1 AND v.receipt_id=$2`, lease, receipts[0].ID).Scan(&canceled, &matches)
	if err != nil || canceled != receipts[0].ID || !matches {
		t.Errorf("canceled settlement = %s, want %s, matches lease void = %t, %v", canceled, receipts[0].ID, matches, err)
	}
}
