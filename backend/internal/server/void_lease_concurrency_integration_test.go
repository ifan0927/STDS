//go:build integration

package server_test

import (
	"context"
	"testing"
	"time"
)

func TestLEASE_049_ConcurrentVoidLeaseAndRent(t *testing.T) {
	for _, tc := range []struct {
		name      string
		voidFirst bool
	}{
		{"LEASE-049 lease void commits first", true},
		{"LEASE-049 rent receipt commits first", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, lease, charge, _ := concurrentReceiptFixture(t, 0)
			// The shared fixture includes a payment for the preceding period.
			// Void it so both operations are initially valid.
			tag, err := pool.Exec(t.Context(), `INSERT INTO leasing_receipt_void (receipt_id, voided_by, voided_at, reason)
				SELECT r.id, $2, now(), '誤收' FROM leasing_receipt r
				JOIN leasing_charge c ON c.id=r.charge_id WHERE c.lease_id=$1`, lease, adminID)
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("void preceding payment: %v, %v", tag, err)
			}
			void := voidLease(asAdmin, lease, "誤建")
			pay := createReceipts(lease, "pay-"+lease, "cash", "2025-12-31", receiptItem{charge, 3000, false})
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			if tc.voidFirst {
				loser := runBlockedPropertyRequest(t, ctx, pool, void, pay, 200, "")
				wantVoidProblem(t, loser, 409, leaseAlreadyVoided)
				checkConcurrentBalance(t, pool, charge, chargeBalance{5800, 0, 5800, false}, 0)
			} else {
				loser := runBlockedPropertyRequest(t, ctx, pool, pay, void, 201, "")
				wantVoidProblem(t, loser, 409, leaseHasRentReceipts)
				checkConcurrentBalance(t, pool, charge, chargeBalance{5800, 3000, 2800, false}, 1)
			}
			var voided, validReceipt bool
			err = pool.QueryRow(ctx, `SELECT l.voided_at IS NOT NULL, EXISTS (
				SELECT FROM leasing_charge c JOIN leasing_receipt r ON r.charge_id=c.id
				LEFT JOIN leasing_receipt_void v ON v.receipt_id=r.id
				WHERE c.lease_id=l.id AND v.id IS NULL
			) FROM leasing_lease l WHERE l.id=$1`, lease).Scan(&voided, &validReceipt)
			if err != nil || voided != tc.voidFirst || validReceipt == tc.voidFirst {
				t.Errorf("voided = %t, valid receipt = %t, %v", voided, validReceipt, err)
			}
		})
	}
}
