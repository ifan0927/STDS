//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
)

func leaseFixture(t *testing.T) (pgx.Tx, contractServer, leaseTerms) {
	t.Helper()
	tx, s := roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months)
		VALUES ($1, 'monthly', 6500, 2), ($1, 'semiannual', 6000, 11)`, room); err != nil {
		t.Fatal(err)
	}
	setTenantDetails(t, tx, inactiveID)
	return tx, s, monthlyLease(room)
}

var overlapError = apigen.FieldError{Field: "startDate", Code: "leasing.lease_period_overlap", Message: "此房間在這段期間已有租約"}

func TestLEASE_031_CreateLeaseErrors(t *testing.T) {
	tx, s, in := leaseFixture(t)
	c := loadContract(t)
	room := apigen.FieldError{Field: "roomId", Code: "leasing.lease_room_unknown", Message: "找不到此房間，請重新選擇"}
	tenant := apigen.FieldError{Field: "tenantId", Code: "leasing.lease_tenant_unknown", Message: "找不到此客戶，請重新選擇"}
	changed := apigen.FieldError{Field: "billingHalfMonths", Code: "leasing.lease_billing_months_changed", Message: "此房間的計費月數已變更，請重新確認租金"}
	before := apigen.FieldError{Field: "endDate", Code: "leasing.lease_end_before_start", Message: "到期日不可早於起租日"}
	check := func(t *testing.T, input leaseTerms, status int, want apigen.FieldError) {
		t.Helper()
		req, rec := s.send(input.request(asStaff, t.Name()))
		c.validate(t, req, rec)
		wantRoomError(t, rec, status, want)
	}
	t.Run("LEASE-031 unknown room alone", func(t *testing.T) {
		bad := in
		bad.RoomID, bad.TenantID, bad.EndDate = unknownID, unknownID, "2025-12-31"
		check(t, bad, 422, room)
	})
	t.Run("LEASE-031 unknown tenant", func(t *testing.T) {
		bad := in
		bad.TenantID = unknownID
		check(t, bad, 422, tenant)
	})
	t.Run("LEASE-032 stale billing months", func(t *testing.T) {
		bad := in
		bad.BillingHalfMonths = 1
		check(t, bad, 409, changed)
	})
	t.Run("LEASE-031 preview validation", func(t *testing.T) {
		bad := in
		bad.EndDate = "2025-12-31"
		check(t, bad, 422, before)
	})
	t.Run("LEASE-031 combined field errors", func(t *testing.T) {
		bad := in
		bad.TenantID, bad.EndDate, bad.BillingHalfMonths = unknownID, "2025-12-31", 1
		req, rec := s.send(bad.request(asStaff, t.Name()))
		c.validate(t, req, rec)
		p := decodeProblem(t, rec)
		if p.Errors == nil || len(*p.Errors) != 3 || !slices.Contains(*p.Errors, tenant) ||
			!slices.Contains(*p.Errors, before) || !slices.Contains(*p.Errors, changed) {
			t.Errorf("want tenant, date and billing errors together, got %d %s", rec.Code, rec.Body)
		}
	})
	checkLeaseCounts(t, tx, in.RoomID, 0, 0)
	t.Run("LEASE-031 overlap and unknown tenant", func(t *testing.T) {
		addLease(t, tx, in.RoomID) // 2026-05-01 through 2027-04-30
		bad := in
		bad.TenantID, bad.EndDate = unknownID, "2026-05-31"
		req, rec := s.send(bad.request(asStaff, t.Name()))
		c.validate(t, req, rec)
		p := decodeProblem(t, rec)
		if p.Errors == nil || len(*p.Errors) != 2 || !slices.Contains(*p.Errors, tenant) || !slices.Contains(*p.Errors, overlapError) {
			t.Errorf("want tenant and overlap errors together, got %d %s", rec.Code, rec.Body)
		}
	})
}

func checkLeaseCounts(t *testing.T, tx pgx.Tx, room string, leases, charges int) {
	t.Helper()
	var n, m int
	err := tx.QueryRow(t.Context(), `SELECT count(DISTINCT l.id), count(c.id) FROM leasing_lease l
		LEFT JOIN leasing_charge c ON c.lease_id = l.id WHERE l.room_id = $1`, room).Scan(&n, &m)
	if err != nil || n != leases || m != charges {
		t.Fatalf("leases = %d, charges = %d, %v, want %d and %d", n, m, err, leases, charges)
	}
}

type leaseCharge struct {
	StartDate, EndDate, DueDate string
	AmountDue                   int
}

type createdLease struct {
	leaseTerms
	ID                             string
	Deposit                        leaseDeposit
	RentCharges                    []leaseCharge
	AllowedActions, BlockedActions []any
}

func postLease(t *testing.T, s contractServer, in leaseTerms, actor, key string) createdLease {
	t.Helper()
	return postLeaseWithDeposit(t, s, in, actor, key, 0)
}

func postLeaseWithDeposit(t *testing.T, s contractServer, in leaseTerms, actor, key string, amount int) createdLease {
	t.Helper()
	req, rec := s.send(in.requestWithDeposit(actor, key, map[string]any{"amount": amount}))
	loadContract(t).validate(t, req, rec)
	var got createdLease
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.ID == "" || got.leaseTerms != in ||
		got.Deposit != (leaseDeposit{Amount: amount, DueDate: in.StartDate}) ||
		len(got.RentCharges) == 0 || got.AllowedActions == nil || got.BlockedActions == nil ||
		len(got.AllowedActions) != 3 || got.AllowedActions[0] != voidLeaseAction || got.AllowedActions[1] != adjustRentAction ||
		got.AllowedActions[2] != renewAction || len(got.BlockedActions) != 0 {
		t.Fatalf("got %d %s, want 201 with %+v, charges and only the lease void, adjust rent and renew actions", rec.Code, rec.Body, in)
	}
	return got
}

func checkStoredLease(t *testing.T, tx pgx.Tx, want createdLease) {
	t.Helper()
	var got leaseTerms
	err := tx.QueryRow(t.Context(), `SELECT room_id, tenant_id, start_date::text, end_date::text,
		cycle, monthly_rent, billing_half_months FROM leasing_lease WHERE id = $1`, want.ID).
		Scan(&got.RoomID, &got.TenantID, &got.StartDate, &got.EndDate, &got.Cycle, &got.MonthlyRent, &got.BillingHalfMonths)
	if err != nil || got != want.leaseTerms {
		t.Fatalf("stored lease = %+v, %v, want %+v", got, err, want.leaseTerms)
	}
	rows, err := tx.Query(t.Context(), `SELECT period_start_date::text, period_end_date::text, due_date::text, amount
		FROM leasing_charge WHERE lease_id = $1 AND kind = 'rent' ORDER BY period_start_date`, want.ID)
	if err != nil {
		t.Fatal(err)
	}
	charges, err := pgx.CollectRows(rows, pgx.RowToStructByPos[leaseCharge])
	if err != nil || !slices.Equal(charges, want.RentCharges) {
		t.Errorf("stored charges = %+v, %v, want %+v", charges, err, want.RentCharges)
	}
	checkLeaseCounts(t, tx, got.RoomID, 1, len(want.RentCharges))
}

func TestLEASE_033_CreateLeasePreviewReplayAndAudit(t *testing.T) {
	for _, actor := range []struct{ header, id string }{{asAdmin, adminID}, {asStaff, activeID}} {
		t.Run(actor.header, func(t *testing.T) {
			tx, s, in := leaseFixture(t)
			var before int64
			if err := tx.QueryRow(t.Context(), "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
				t.Fatal(err)
			}
			// Include discounted full periods above int32 and a partial last period.
			in.Cycle, in.MonthlyRent, in.BillingHalfMonths, in.EndDate = "semiannual", 500000000, 11, "2027-02-11"
			_, rec := s.send(rentPreview(actor.header, in.RoomID, in.StartDate, in.EndDate, in.Cycle, in.MonthlyRent))
			var preview struct{ Periods []leaseCharge }
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &preview) != nil || len(preview.Periods) != 3 {
				t.Fatalf("preview = %d %s", rec.Code, rec.Body)
			}
			first := postLease(t, s, in, actor.header, in.RoomID)
			if !slices.Equal(first.RentCharges, preview.Periods) {
				t.Fatalf("charges = %+v, preview = %+v", first.RentCharges, preview.Periods)
			}
			again := postLease(t, s, in, actor.header, in.RoomID)
			if first.ID != again.ID || !slices.Equal(first.RentCharges, again.RentCharges) {
				t.Errorf("replay = %+v, want %+v", again, first)
			}
			checkStoredLease(t, tx, first)
			var total, matching int
			err := tx.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE actor_id = $1 AND target_type = 'lease' AND target_id = $2)
				FROM platform_audit_log WHERE action = 'leasing.lease.create' AND id > $3`, actor.id, first.ID, before).Scan(&total, &matching)
			if err != nil || total != 1 || matching != 1 {
				t.Errorf("audits = %d, matching = %d, %v, want one targeting the lease", total, matching, err)
			}
		})
	}
}

func TestLEASE_032_LeaseSurvivesRoomRepricing(t *testing.T) {
	tx, s, in := leaseFixture(t)
	in.Cycle, in.BillingHalfMonths, in.EndDate = "semiannual", 11, "2026-08-20"
	lease := postLease(t, s, in, asStaff, in.RoomID)
	checkStoredLease(t, tx, lease)
	update := roomUpdateWith(t, updateRoom(asStaff, in.RoomID, "101"), map[string]any{
		"rents": []any{rentInput("semiannual", 9000, 12)},
	})
	room := roomResponse(t, s, update, 200)
	if len(room.Rents) != 1 || room.Rents[0].MonthlyRent != 9000 || room.Rents[0].BillingHalfMonths != 12 {
		t.Fatalf("room pricing did not change: %+v", room.Rents)
	}
	checkStoredLease(t, tx, lease)
}

func TestLEASE_033_ZeroChargeBoundary(t *testing.T) {
	tx, s, in := leaseFixture(t)
	in.MonthlyRent, in.EndDate = 14, "2026-02-01"
	req, rec := s.send(in.request(asStaff, "fourteen"))
	loadContract(t).validate(t, req, rec)
	wantRoomError(t, rec, 422, apigen.FieldError{
		Field: "monthlyRent", Code: "leasing.lease_due_zero", Message: "月租金太低，有一期的應繳是 0 元，請調整月租金",
	})
	checkLeaseCounts(t, tx, in.RoomID, 0, 0)
	in.MonthlyRent = 15
	got := postLease(t, s, in, asStaff, "fifteen")
	if len(got.RentCharges) != 2 || got.RentCharges[0].AmountDue != 15 || got.RentCharges[1].AmountDue != 1 {
		t.Errorf("charges = %+v, want 15 and 1", got.RentCharges)
	}
	checkStoredLease(t, tx, got)
}

func TestLEASE_033_ChargeFailureRollsBackAndRetries(t *testing.T) {
	tx, s, in := leaseFixture(t)
	ctx := t.Context()
	var before int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
		t.Fatal(err)
	}
	// Reject only the second of three valid charges inside this test transaction.
	if _, err := tx.Exec(ctx, `ALTER TABLE leasing_charge ADD CONSTRAINT reject_february
		CHECK (period_start_date <> DATE '2026-02-01') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	req, rec := s.send(in.request(asStaff, in.RoomID))
	loadContract(t).validate(t, req, rec)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Fatalf("charge insert failure = %d %s, want internal error", rec.Code, rec.Body)
	}
	checkLeaseCounts(t, tx, in.RoomID, 0, 0)
	var audits, keys int
	err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM platform_audit_log WHERE action = 'leasing.lease.create' AND id > $2),
		(SELECT count(*) FROM platform_idempotency_key WHERE key = $1)`, in.RoomID, before).Scan(&audits, &keys)
	if err != nil || audits != 0 || keys != 0 {
		t.Fatalf("audits = %d, keys = %d, %v, want none", audits, keys, err)
	}
	if _, err := tx.Exec(ctx, "ALTER TABLE leasing_charge DROP CONSTRAINT reject_february"); err != nil {
		t.Fatal(err)
	}
	got := postLease(t, s, in, asStaff, in.RoomID)
	checkStoredLease(t, tx, got)
	checkLeaseCounts(t, tx, in.RoomID, 1, 3)
}

func TestLEASE_031_LeaseOverlapBoundary(t *testing.T) {
	tx, s, in := leaseFixture(t)
	addLease(t, tx, in.RoomID) // 2026-05-01 through 2027-04-30 inclusive
	in.StartDate, in.EndDate = "2027-04-30", "2027-05-31"
	req, rec := s.send(in.request(asStaff, "overlap"))
	loadContract(t).validate(t, req, rec)
	wantRoomError(t, rec, 409, overlapError)
	checkLeaseCounts(t, tx, in.RoomID, 1, 0)
	in.StartDate = "2027-05-01"
	postLease(t, s, in, asStaff, "adjacent")
	checkLeaseCounts(t, tx, in.RoomID, 2, 1)
}

func TestLEASE_031_LeaseExclusionConflict(t *testing.T) {
	tx, s, in := leaseFixture(t)
	addLease(t, tx, in.RoomID)
	// Move the start after the precheck so the actual exclusion constraint fires.
	if _, err := tx.Exec(t.Context(), `
		CREATE FUNCTION pg_temp.shift_start() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN NEW.start_date := NEW.start_date - 1; RETURN NEW; END $$;
		CREATE TRIGGER shift_start BEFORE INSERT ON leasing_lease
		FOR EACH ROW EXECUTE FUNCTION pg_temp.shift_start()`); err != nil {
		t.Fatal(err)
	}
	in.StartDate, in.EndDate = "2027-05-01", "2027-05-31"
	_, rec := s.send(in.request(asAdmin, "exclusion"))
	wantRoomError(t, rec, 409, overlapError)
	checkLeaseCounts(t, tx, in.RoomID, 1, 0)
}
