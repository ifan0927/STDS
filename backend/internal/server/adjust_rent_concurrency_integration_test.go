//go:build integration

package server_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func checkRentBalance(t *testing.T, pool *pgxpool.Pool, charge string, want chargeBalance, receipts int) {
	t.Helper()
	var got chargeBalance
	var original int64
	var count int
	err := pool.QueryRow(t.Context(), `SELECT b.amount_due, b.amount_received, b.amount_outstanding, b.is_settled,
		c.amount, (SELECT count(*) FROM leasing_receipt WHERE charge_id=c.id)
		FROM leasing_charge_balance b JOIN leasing_charge c ON c.id=b.charge_id WHERE c.id=$1`, charge).
		Scan(&got.Due, &got.Received, &got.Outstanding, &got.Settled, &original, &count)
	if err != nil || got != want || original != want.Due || count != receipts {
		t.Errorf("balance=%+v original=%d receipts=%d, %v, want %+v and %d receipts", got, original, count, err, want, receipts)
	}
}

func TestLEASE_047_ConcurrentRentAndReceipt(t *testing.T) {
	for _, first := range []string{"receipt", "adjustment"} {
		t.Run("LEASE-047 "+first+" commits first", func(t *testing.T) {
			pool, id, charge := unpaidJuneCharge(t)
			s := facilityServer(t, pool, pool)
			token := readPreview(t, s, adjustmentPreview(asAdmin, id, charge, 6100)).PreviewToken
			save := adjustRent(asAdmin, id, charge, 6100, token)
			pay := createReceipts(id, "pay-"+id, "cash", "2025-12-31", receiptItem{charge, 1000, false})
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			wantChanges := 0
			if first == "receipt" {
				loser := runBlockedPropertyRequest(t, ctx, pool, pay, save, 201, "")
				wantVoidProblem(t, loser, 409, unavailablePeriod)
				checkRentBalance(t, pool, charge, chargeBalance{8000, 1000, 7000, false}, 1)
			} else {
				loser := runBlockedPropertyRequest(t, ctx, pool, save, pay, 200, "")
				wantRoomError(t, loser, 422, unknownReceiptCharge)
				wantChanges = 1
				var replacement string
				err := pool.QueryRow(ctx, `SELECT id FROM leasing_charge WHERE lease_id=$1
					AND period_start_date='2026-06-01' AND superseded_by_change_id IS NULL`, id).Scan(&replacement)
				if err != nil || replacement == charge {
					t.Fatalf("expected June replacement, got %s, %v", replacement, err)
				}
				checkRentBalance(t, pool, replacement, chargeBalance{6100, 0, 6100, false}, 0)
			}
			if n := countRows(t, pool, "SELECT count(*) FROM leasing_lease_change WHERE lease_id=$1", id); n != wantChanges {
				t.Errorf("changes = %d, want %d", n, wantChanges)
			}
			if n := countRows(t, pool, `SELECT count(*) FROM leasing_charge c JOIN leasing_receipt r ON r.charge_id=c.id
				WHERE c.lease_id=$1 AND c.superseded_by_change_id IS NOT NULL`, id); n != 0 {
				t.Errorf("%d receipts on superseded charges", n)
			}
		})
	}
}

func TestLEASE_047_ConcurrentRentAdjustments(t *testing.T) {
	pool, id, june := unpaidJuneCharge(t)
	var july string
	err := pool.QueryRow(t.Context(), insertCharge, id, "rent", "2026-07-01", "2026-07-31", 8000).Scan(&july)
	if err != nil {
		t.Fatal(err)
	}
	s := facilityServer(t, pool, pool)
	// The first adjustment leaves the second starting charge selectable.
	a := readPreview(t, s, adjustmentPreview(asStaff, id, july, 6500))
	b := readPreview(t, s, adjustmentPreview(asAdmin, id, june, 6100))
	first := adjustRent(asStaff, id, july, 6500, a.PreviewToken)
	second := adjustRent(asAdmin, id, june, 6100, b.PreviewToken)
	second.idempotencyKey = "other-" + id
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	loser := runBlockedPropertyRequest(t, ctx, pool, first, second, 200, "")
	wantVoidProblem(t, loser, 409, outdatedRent)
	var changes, audits, rent, julyAmount int
	err = pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM leasing_lease_change WHERE lease_id=l.id),
		(SELECT count(*) FROM platform_audit_log WHERE action='leasing.lease.adjust_rent' AND target_id=l.id::text),
		l.monthly_rent, (SELECT amount FROM leasing_charge WHERE lease_id=l.id AND period_start_date='2026-07-01'
			AND superseded_by_change_id IS NULL) FROM leasing_lease l WHERE l.id=$1`, id).Scan(&changes, &audits, &rent, &julyAmount)
	if err != nil || changes != 1 || audits != 1 || rent != 6500 || julyAmount != 6500 {
		t.Errorf("changes=%d audits=%d rent=%d July=%d, %v", changes, audits, rent, julyAmount, err)
	}
	checkRentBalance(t, pool, june, chargeBalance{8000, 0, 8000, false}, 0)
}

func TestLEASE_047_AdjustRentLockOrder(t *testing.T) {
	pool, id, charge := unpaidJuneCharge(t)
	token := readPreview(t, facilityServer(t, pool, pool), adjustmentPreview(asAdmin, id, charge, 6100)).PreviewToken
	trace := &leaseTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	// Observe the actual transaction at the point of replacement.
	_, err = conn.Exec(t.Context(), `CREATE FUNCTION check_rent_isolation() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF current_setting('transaction_isolation') <> 'read committed' THEN
				RAISE EXCEPTION 'expected read committed';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER check_rent_isolation BEFORE UPDATE ON leasing_charge
		FOR EACH ROW EXECUTE FUNCTION check_rent_isolation()`)
	if err != nil {
		t.Fatal(err)
	}
	trace.statements = nil
	saveRent(t, facilityServer(t, pool, conn), adjustRent(asAdmin, id, charge, 6100, token))
	lock := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "from leasing_lease ") &&
			(strings.Contains(sql, "for update") || strings.Contains(sql, "for no key update"))
	})
	read := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "from leasing_charge") || strings.Contains(sql, "join leasing_charge") || strings.Contains(sql, "leasing_receipt")
	})
	if lock < 0 || read <= lock {
		t.Errorf("want lease lock before reading schedule: %q", trace.statements)
	}
}

func TestLEASE_047_ConcurrentRentAdjustmentsFromSamePeriod(t *testing.T) {
	pool, id, june := unpaidJuneCharge(t)
	s := facilityServer(t, pool, pool)
	a := readPreview(t, s, adjustmentPreview(asStaff, id, june, 6500))
	b := readPreview(t, s, adjustmentPreview(asAdmin, id, june, 6100))
	first := adjustRent(asStaff, id, june, 6500, a.PreviewToken)
	second := adjustRent(asAdmin, id, june, 6100, b.PreviewToken)
	second.idempotencyKey = "other-" + id

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	loser := runBlockedPropertyRequest(t, ctx, pool, first, second, 200, "")
	// The winner superseded the selected charge. Validate it before comparing tokens.
	wantVoidProblem(t, loser, 409, unavailablePeriod)

	var changes, audits, periods, rent int
	var winner bool
	var replacement string
	err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM leasing_lease_change WHERE lease_id=l.id),
		(SELECT count(*) FROM platform_audit_log WHERE action='leasing.lease.adjust_rent' AND target_id=l.id::text),
		(SELECT count(*) FROM leasing_charge WHERE lease_id=l.id AND period_start_date='2026-06-01'),
		l.monthly_rent, ch.changed_by=$3 AND ch.new_monthly_rent=6500 AND current_charge.monthly_rent=6500,
		current_charge.id
		FROM leasing_lease l
		JOIN leasing_charge old ON old.lease_id=l.id AND old.id=$2
		JOIN leasing_lease_change ch ON ch.id=old.superseded_by_change_id
		JOIN leasing_charge current_charge ON current_charge.lease_id=l.id
			AND current_charge.period_start_date=old.period_start_date AND current_charge.superseded_by_change_id IS NULL
		WHERE l.id=$1`, id, june, activeID).Scan(&changes, &audits, &periods, &rent, &winner, &replacement)
	if err != nil || changes != 1 || audits != 1 || periods != 2 || rent != 6500 || !winner || replacement == june {
		t.Fatalf("changes=%d audits=%d June rows=%d rent=%d winner=%t replacement=%s, %v",
			changes, audits, periods, rent, winner, replacement, err)
	}
	checkRentBalance(t, pool, replacement, chargeBalance{6500, 0, 6500, false}, 0)
}
