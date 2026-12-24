//go:build integration

package server_test

import (
	"context"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLEASE_006_ConcurrentPhoneRemovalAndAssignment(t *testing.T) {
	for _, tc := range []struct {
		name, lowRole string
		assignFirst   bool
	}{
		{"remove before landlord", "", false},
		{"landlord before removal", "", true},
		{"remove before higher ID landlord", "contact", false},
		{"remove before higher ID contact", "landlord", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			pool := openDB(t)
			var ids []string
			defer func() {
				if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_property WHERE landlord_id = ANY($1::uuid[])", ids); err != nil {
					t.Error(err)
				}
				if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE id = ANY($1::uuid[])", ids); err != nil {
					t.Error(err)
				}
			}()
			for range 2 {
				var id string
				if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&id); err != nil {
					t.Fatal(err)
				}
				ids = append(ids, id)
			}
			slices.Sort(ids)
			low, high := ids[0], ids[1]
			addPropertyPhone(t, pool, low, high)
			remove := updateParty(asAdmin, high, partyBody)
			assign := createProperty(asStaff, high, "河岸"+high, "一號", high)
			refused := propertyPhoneRequired("landlordId")
			var lockedID string
			switch tc.lowRole {
			case "contact":
				lockedID = low
				assign = withPropertyContact(t, assign, low)
			case "landlord":
				lockedID = low
				assign = withPropertyContact(t, createProperty(asStaff, high, "河岸"+high, "一號", low), high)
				refused = propertyPhoneRequired("contactId")
			}

			first, second, status, want := remove, assign, 200, 0
			if tc.assignFirst {
				first, second, status, want = assign, remove, 201, 1
				refused = partyPhoneRequired()
			}
			loser := runBlockedPropertyRequest(t, ctx, pool, first, second, status, lockedID)
			var properties, phones int
			err := pool.QueryRow(ctx, `SELECT
				(SELECT count(*) FROM leasing_property WHERE landlord_id = $1 OR contact_id = $1),
				(SELECT count(*) FROM leasing_party_phone WHERE party_id = $1)`, high).Scan(&properties, &phones)
			if err != nil {
				t.Fatal(err)
			}
			if properties != want || phones != want {
				t.Errorf("committed assignments = %d, phones = %d, want %d of each", properties, phones, want)
			}
			wantPropertyError(t, loser, 422, refused)
		})
	}
}

// Keep the successful request's writes uncommitted until PostgreSQL confirms
// the second request is waiting on that transaction.
func runBlockedPropertyRequest(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	first, second contractRequest, status int, lockedID string,
) *httptest.ResponseRecorder {
	t.Helper()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var requests sync.WaitGroup
	defer requests.Wait()
	defer func() { _ = tx.Rollback(t.Context()) }()
	a, b := facilityServer(t, pool, tx), facilityServer(t, pool, conn)
	_, rec := a.send(first)
	if rec.Code != status {
		t.Fatalf("first %s = %d %s, want %d", first.method, rec.Code, rec.Body, status)
	}

	result := make(chan *httptest.ResponseRecorder, 1)
	pid := conn.Conn().PgConn().PID()
	requests.Go(func() {
		_, response := b.send(second)
		result <- response
	})
	for {
		var blocked bool
		if err := tx.QueryRow(ctx, "SELECT pg_backend_pid() = ANY(pg_blocking_pids($1))", pid).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case early := <-result:
			t.Fatalf("second %s finished before commit: %d %s", second.method, early.Code, early.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if lockedID != "" {
		// While waiting on the higher ID, POST must already hold the lower
		// one. A foreign key's implicit KEY SHARE alone would not block this.
		var available bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM leasing_party WHERE id = $1
			FOR NO KEY UPDATE SKIP LOCKED)`, lockedID).Scan(&available)
		if err != nil || available {
			t.Errorf("lower ID should already be locked: available = %t, %v", available, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return <-result
}
