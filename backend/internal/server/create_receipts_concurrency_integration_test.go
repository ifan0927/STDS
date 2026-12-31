//go:build integration

package server_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/apigen"
)

func concurrentReceiptFixture(t *testing.T, prior int) (*pgxpool.Pool, string, string, string) {
	t.Helper()
	shared := openDB(t)
	_, in := concurrentLeaseFixture(t, shared)
	pool := receiptPool(t, shared)
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	lease, _ := rentReceipt(t, tx, in)
	charge := insertLeaseRow(t, tx, insertCharge, lease, "rent", "2026-06-01", "2026-06-30", 5800)
	var receipt string
	if prior > 0 {
		receipt = insertLeaseRow(t, tx, insertPayment, charge, prior, activeID, false)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return pool, lease, charge, receipt
}

func checkConcurrentBalance(t *testing.T, pool *pgxpool.Pool, charge string, want chargeBalance, count int) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	checkBalance(t, tx, charge, want)
	var got int
	err = tx.QueryRow(t.Context(), "SELECT count(*) FROM leasing_receipt WHERE charge_id=$1", charge).Scan(&got)
	if err != nil || got != count {
		t.Errorf("receipts = %d, %v, want %d", got, err, count)
	}
}

func TestLEASE_044_ConcurrentReceipts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		amount int
		want   apigen.FieldError
	}{
		{"LEASE-044 full payments", 5800, nothingOutstanding},
		{"LEASE-044 partial payments", 3000, exceedsOutstanding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, lease, charge, _ := concurrentReceiptFixture(t, 0)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			first := createReceipts(lease, "first-"+lease, "cash", "2025-12-31", receiptItem{charge, tc.amount, false})
			second := first
			second.actor, second.idempotencyKey = asAdmin, "second-"+lease
			loser := runBlockedPropertyRequest(t, ctx, pool, first, second, 201, "")
			wantRoomError(t, loser, 409, tc.want)
			paid := int64(tc.amount)
			checkConcurrentBalance(t, pool, charge, chargeBalance{5800, paid, 5800 - paid, false}, 1)
		})
	}
}

func TestLEASE_044_ConcurrentReceiptAndAdjustment(t *testing.T) {
	t.Run("LEASE-044 adjustment commits first", func(t *testing.T) {
		pool, lease, charge, _ := concurrentReceiptFixture(t, 0)
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		adjust := adjustCharge(asAdmin, lease, charge, 5500)
		pay := createReceipts(lease, "pay-"+lease, "cash", "2025-12-31", receiptItem{charge, 5800, false})
		loser := runBlockedPropertyRequest(t, ctx, pool, adjust, pay, 200, "")
		wantRoomError(t, loser, 409, exceedsOutstanding)
		checkConcurrentBalance(t, pool, charge, chargeBalance{5500, 0, 5500, false}, 0)
	})
	t.Run("LEASE-044 receipt commits first", func(t *testing.T) {
		pool, lease, charge, _ := concurrentReceiptFixture(t, 0)
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		adjust := adjustCharge(asAdmin, lease, charge, 5500)
		pay := createReceipts(lease, "pay-"+lease, "cash", "2025-12-31", receiptItem{charge, 5800, false})
		loser := runBlockedPropertyRequest(t, ctx, pool, pay, adjust, 201, "")
		wantVoidProblem(t, loser, 409, chargeHasReceipts)
		checkConcurrentBalance(t, pool, charge, chargeBalance{5800, 5800, 0, false}, 1)
	})
}

func TestLEASE_044_ConcurrentReceiptAndVoid(t *testing.T) {
	for _, tc := range []struct {
		name      string
		voidFirst bool
		amount    int
	}{
		{"LEASE-044 void commits first", true, 5800},
		{"LEASE-044 receipt commits first", false, 2800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, lease, charge, prior := concurrentReceiptFixture(t, 3000)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			pay := createReceipts(lease, "pay-"+lease, "cash", "2025-12-31", receiptItem{charge, tc.amount, false})
			void := voidReceipt(asAdmin, lease, prior, "誤記")
			first, second, firstStatus, secondStatus := pay, void, 201, 200
			if tc.voidFirst {
				first, second, firstStatus, secondStatus = void, pay, 200, 201
			}
			rec := runBlockedPropertyRequest(t, ctx, pool, first, second, firstStatus, "")
			if rec.Code != secondStatus {
				t.Fatalf("second response = %d %s, want %d", rec.Code, rec.Body, secondStatus)
			}
			if n := countRows(t, pool, "SELECT count(*) FROM leasing_receipt_void WHERE receipt_id=$1", prior); n != 1 {
				t.Errorf("voids of prior receipt = %d, want 1", n)
			}
			paid := int64(tc.amount)
			checkConcurrentBalance(t, pool, charge, chargeBalance{5800, paid, 5800 - paid, false}, 2)
		})
	}
}
