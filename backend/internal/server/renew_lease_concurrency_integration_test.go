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

func concurrentRenewal(t *testing.T) (*pgxpool.Pool, leaseTerms, string, string, contractRequest) {
	t.Helper()
	shared := openDB(t)
	_, in := concurrentLeaseFixture(t, shared)
	pool := receiptPool(t, shared)
	for _, user := range contractPeople() {
		if !user.LoggedIn || !user.Active {
			continue
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO platform_user(id, email, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)`, user.ID, user.Email, user.DisplayName, user.CreatedAt); err != nil {
			t.Fatal(err)
		}
	}
	s := facilityServer(t, pool, pool)
	id := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	details, _ := readDetails(t, s, id)
	last := details.Charges[len(details.Charges)-1].Id.String()
	preview := readPreview(t, s, renewalPreview(asAdmin, id, "2026-03-31", 6000))
	checkPreview(t, preview, []string{last}, nil, 0, 17400, periodDue("2026-03-01", "2026-03-31", 5800, 5800, false, true))
	return pool, in, id, last, renewLease(asAdmin, id, "2026-03-31", 6000, preview.PreviewToken)
}

func TestLEASE_031_ConcurrentRenewalAndNextLease(t *testing.T) {
	for _, first := range []string{"renewal", "next lease"} {
		t.Run("LEASE-031 "+first+" commits first", func(t *testing.T) {
			pool, next, id, _, save := concurrentRenewal(t)
			next.StartDate, next.EndDate = "2026-03-31", "2026-04-30"
			create := next.request(asStaff, "next-"+id)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			wantEnd, wantLeases, wantChanges := "2026-03-31", 1, 1
			if first == "renewal" {
				loser := runBlockedPropertyRequest(t, ctx, pool, save, create, 200, "")
				wantRoomError(t, loser, 409, overlapError)
			} else {
				loser := runBlockedPropertyRequest(t, ctx, pool, create, save, 201, "")
				want := overlapError
				want.Field = "endDate"
				wantRoomError(t, loser, 409, want)
				wantEnd, wantLeases, wantChanges = "2026-03-11", 2, 0
			}
			var end string
			var leases, changes int
			err := pool.QueryRow(ctx, `SELECT end_date::text,
				(SELECT count(*) FROM leasing_lease WHERE room_id=$2),
				(SELECT count(*) FROM leasing_lease_change WHERE lease_id=$1)
				FROM leasing_lease WHERE id=$1`, id, next.RoomID).Scan(&end, &leases, &changes)
			if err != nil || end != wantEnd || leases != wantLeases || changes != wantChanges {
				t.Errorf("end=%s leases=%d changes=%d, %v", end, leases, changes, err)
			}
		})
	}
}

func TestLEASE_048_ConcurrentRenewalAndReceipt(t *testing.T) {
	for _, first := range []string{"receipt", "renewal"} {
		t.Run("LEASE-048 "+first+" commits first", func(t *testing.T) {
			pool, _, id, last, save := concurrentRenewal(t)
			pay := createReceipts(id, "pay-"+id, "cash", "2025-12-31", receiptItem{last, 2123, false})
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			wantChanges := 0
			if first == "receipt" {
				loser := runBlockedPropertyRequest(t, ctx, pool, pay, save, 201, "")
				wantVoidProblem(t, loser, 409, outdatedRent)
				checkRentBalance(t, pool, last, chargeBalance{2123, 2123, 0, false}, 1)
			} else {
				loser := runBlockedPropertyRequest(t, ctx, pool, save, pay, 200, "")
				wantRoomError(t, loser, 422, unknownReceiptCharge)
				wantChanges = 1
				var replacement string
				err := pool.QueryRow(ctx, `SELECT id FROM leasing_charge WHERE lease_id=$1
					AND period_start_date='2026-03-01' AND period_end_date='2026-03-31'
					AND superseded_by_change_id IS NULL`, id).Scan(&replacement)
				if err != nil || replacement == last {
					t.Fatalf("expected March replacement, got %s, %v", replacement, err)
				}
				checkRentBalance(t, pool, replacement, chargeBalance{5800, 0, 5800, false}, 0)
			}
			if n := countRows(t, pool, "SELECT count(*) FROM leasing_lease_change WHERE lease_id=$1", id); n != wantChanges {
				t.Errorf("changes=%d, want %d", n, wantChanges)
			}
			if n := countRows(t, pool, `SELECT count(*) FROM leasing_charge c JOIN leasing_receipt r ON r.charge_id=c.id
				WHERE c.lease_id=$1 AND c.superseded_by_change_id IS NOT NULL`, id); n != 0 {
				t.Errorf("%d receipts on superseded charges", n)
			}
		})
	}
}

func TestLEASE_048_RenewLockOrder(t *testing.T) {
	pool, _, _, _, save := concurrentRenewal(t)
	trace := &leaseTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	_, err = conn.Exec(t.Context(), `CREATE FUNCTION check_renewal_isolation() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF current_setting('transaction_isolation') <> 'read committed' THEN
				RAISE EXCEPTION 'expected read committed';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER check_renewal_isolation BEFORE UPDATE ON leasing_charge
		FOR EACH ROW EXECUTE FUNCTION check_renewal_isolation()`)
	if err != nil {
		t.Fatal(err)
	}
	trace.statements = nil
	saveRent(t, facilityServer(t, pool, conn), save)
	lock := func(table string) int {
		return slices.IndexFunc(trace.statements, func(sql string) bool {
			return strings.Contains(sql, "from "+table+" ") &&
				(strings.Contains(sql, "for update") || strings.Contains(sql, "for no key update"))
		})
	}
	property, room, lease := lock("leasing_property"), lock("leasing_room"), lock("leasing_lease")
	read := slices.IndexFunc(trace.statements, func(sql string) bool {
		return strings.Contains(sql, "from leasing_charge") || strings.Contains(sql, "join leasing_charge") || strings.Contains(sql, "leasing_receipt")
	})
	if property < 0 || room <= property || lease <= room || read <= lease {
		t.Errorf("want property, room, lease locks before reading schedule: %q", trace.statements)
	}
}
