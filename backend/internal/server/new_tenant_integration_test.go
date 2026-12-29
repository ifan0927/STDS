//go:build integration

package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

// leaseFixture starts with the landlord and one existing tenant.
func checkNewPartyCount(t *testing.T, tx pgx.Tx, want int) {
	t.Helper()
	var count int
	err := tx.QueryRow(t.Context(), "SELECT count(*) FROM leasing_party WHERE id NOT IN ($1, $2)", adminID, inactiveID).Scan(&count)
	if err != nil || count != want {
		t.Fatalf("new parties = %d, %v, want %d", count, err, want)
	}
}

func newTenantResult(t *testing.T, rec *httptest.ResponseRecorder, in leaseTerms) createdLease {
	t.Helper()
	var lease createdLease
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &lease) != nil || lease.ID == "" ||
		lease.TenantID == "" || lease.TenantID == inactiveID || lease.TenantID == adminID {
		t.Fatalf("want 201 with a new lease and tenant, got %d", rec.Code)
	}
	in.TenantID = lease.TenantID
	if lease.leaseTerms != in || len(lease.RentCharges) == 0 {
		t.Error("unexpected lease terms or missing charges")
	}
	return lease
}

func TestLEASE_036_StoreNewTenant(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct{ category, kind, raw, normalized string }{
		{"person", "national_id", "　ａ１００００１２３１ ", "A100001231"},
		{"person", "resident_permit", "A800001235", "A800001235"},
		{"person", "passport", "test1234", "TEST1234"},
		{"company", "business_id", "００００１２７４", "00001274"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			tx, s, in := leaseFixture(t)
			tenant := map[string]any{
				"category": tc.category, "name": "　測試 ", "phones": []string{" 02-123#4　"},
				"identityType": tc.kind, "identityNumber": tc.raw,
			}
			want := map[string]string{"emergencyContact": "聯絡人"}
			if tc.category == "person" {
				want["birthDate"], want["registeredAddress"], want["occupation"] = "2000-02-29", "測試路", "設計師"
			}
			for k, v := range want {
				tenant[k] = v
			}
			req, rec := s.send(newTenantRequest(in, asAdmin, in.RoomID, tenant))
			c.validate(t, req, rec)
			lease := newTenantResult(t, rec, in)
			checkStoredLease(t, tx, lease)
			checkNewPartyCount(t, tx, 1)
			checkTenantDetails(t, tx, lease.TenantID, "測試", "02-123#4", tc.kind, tc.normalized)
			if id := checkPartyDetails(t, c, s, viewParty(asStaff, lease.TenantID), 200, want); id != lease.TenantID {
				t.Error("party does not match the lease tenant")
			}
			var category string
			if err := tx.QueryRow(t.Context(), "SELECT category FROM leasing_party WHERE id=$1", lease.TenantID).Scan(&category); err != nil || category != tc.category {
				t.Errorf("category = %q, %v, want %s", category, err, tc.category)
			}
		})
	}
}

func TestLEASE_036_IdentityTaken(t *testing.T) {
	tx, s, in := leaseFixture(t)
	before := leaseAuditStart(t, tx)
	tenant := passportTenant(tenantPassport(inactiveID))
	r := newTenantRequest(in, asStaff, in.RoomID, tenant)
	req, rec := s.send(r)
	loadContract(t).validate(t, req, rec)
	wantIdentityError(t, rec, 409, newTenantTaken)
	checkNewPartyCount(t, tx, 0)
	checkTenantDetails(t, tx, inactiveID, "王明", "9", "passport", tenantPassport(inactiveID))
	checkLeaseRefusal(t, tx, rec, in.RoomID, r.idempotencyKey, before)
}

func TestLEASE_036_OverlapThenChangeDates(t *testing.T) {
	tx, s, in := leaseFixture(t)
	addLease(t, tx, in.RoomID)
	tenant := passportTenant("TEST1234")
	overlap := in
	overlap.EndDate = "2026-05-01"
	c := loadContract(t)
	req, rec := s.send(newTenantRequest(overlap, asStaff, "overlap-"+in.RoomID, tenant))
	c.validate(t, req, rec)
	wantRoomError(t, rec, 409, overlapError)
	checkNewPartyCount(t, tx, 0)
	checkLeaseCounts(t, tx, in.RoomID, 1, 0)

	req, rec = s.send(newTenantRequest(in, asStaff, "corrected-"+in.RoomID, tenant))
	c.validate(t, req, rec)
	lease := newTenantResult(t, rec, in)
	checkNewPartyCount(t, tx, 1)
	checkTenantDetails(t, tx, lease.TenantID, "測試", "123", "passport", "TEST1234")
	checkLeaseCounts(t, tx, in.RoomID, 2, 3)
}

func TestLEASE_036_NewTenantReplayAndAudit(t *testing.T) {
	tx, s, in := leaseFixture(t)
	before := leaseAuditStart(t, tx)
	const raw = "ｔｅｓｔ１２３４"
	r := newTenantRequest(in, asStaff, in.RoomID, passportTenant(raw))
	_, first := s.send(r)
	lease := newTenantResult(t, first, in)
	ciphertext, lookup := storedIdentity(t, tx, lease.TenantID, "passport", "TEST1234")
	var hash, result string
	err := tx.QueryRow(t.Context(), `SELECT request_hash, result::text FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2 AND action='leasing.lease.create'`, activeID, r.idempotencyKey).Scan(&hash, &result)
	if err != nil {
		t.Fatal(err)
	}
	// Rebuild the request using the verified lookup, independently of the input marshaler.
	party := fmt.Sprintf(`{"Category":"person","Name":"測試","Phones":["123"],"IdentityType":"passport","IdentityNumber":%q}`, base64.StdEncoding.EncodeToString(lookup))
	input := fmt.Sprintf(`{"RoomID":%q,"TenantID":"","StartDate":"%sT00:00:00Z","EndDate":"%sT00:00:00Z",`+
		`"Cycle":%q,"MonthlyRent":%d,"BillingHalfMonths":%d,"DepositAmount":0,"NewTenant":%s}`,
		in.RoomID, in.StartDate, in.EndDate, in.Cycle, in.MonthlyRent, in.BillingHalfMonths, party)
	want := sha256.Sum256([]byte("leasing.lease.create\n" + input))
	if hash != hex.EncodeToString(want[:]) {
		t.Error("lease request hash must include the identity lookup in place of the number")
	}
	rejectIdentityLeaks(t, result, raw, "TEST1234", string(ciphertext), string(lookup))
	_, replay := s.send(r)
	if replay.Code != 201 || !bytes.Equal(first.Body.Bytes(), replay.Body.Bytes()) {
		t.Error("replay did not return the original lease")
	}
	// Change only digits hidden by the mask.
	_, changed := s.send(newTenantRequest(in, asStaff, r.idempotencyKey, passportTenant("ｔｅｓｔ９９３４")))
	if changed.Code != 422 || decodeProblem(t, changed).Code != "platform.idempotency_key_reused" {
		t.Errorf("changed identity: got %d, want key reuse error", changed.Code)
	}
	rejectIdentityLeaks(t, changed.Body.String(), raw, "TEST1234", "ｔｅｓｔ９９３４", "TEST9934")
	checkStoredLease(t, tx, lease)
	checkNewPartyCount(t, tx, 1)
	checkNewTenantAudit(t, tx, before, lease.ID)
}

func checkNewTenantAudit(t *testing.T, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, before int64, leaseID string) {
	t.Helper()
	var count, matching int
	err := db.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE action='leasing.lease.create'
		AND actor_id=$1 AND target_type='lease' AND target_id=$2) FROM platform_audit_log WHERE id > $3`,
		activeID, leaseID, before).Scan(&count, &matching)
	if err != nil || count != 1 || matching != 1 {
		t.Errorf("audits = %d, matching = %d, %v, want only one lease creation", count, matching, err)
	}
}

func TestLEASE_036_NewTenantPrivacy(t *testing.T) {
	for _, tc := range []struct {
		name, raw, normalized string
		status                int
		code                  string
	}{
		{"created", "ｔｅｓｔ１２３４", "TEST1234", 201, ""},
		{"duplicate", tenantPassport(inactiveID), tenantPassport(inactiveID), 409, "leasing.party_identity_taken"},
		{"invalid", "test-1234", "TEST-1234", 422, "leasing.party_passport_invalid"},
		{"charge failure", "fail1234", "FAIL1234", 500, "platform.internal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, _, in := leaseFixture(t)
			pool := openDB(t)
			ctx := t.Context()
			if tc.status == 500 {
				// Fail after the tenant and lease inserts.
				if _, err := tx.Exec(ctx, `ALTER TABLE leasing_charge ADD CONSTRAINT reject_rent CHECK (kind <> 'rent') NOT VALID`); err != nil {
					t.Fatal(err)
				}
			}
			var access, problems bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&problems, nil)))
			defer slog.SetDefault(previous)
			h, err := server.New(server.Config{
				Logger: slog.New(slog.NewJSONHandler(&access, nil)), Authenticate: authenticateFromHeader,
				Deps:            usecase.NewDeps(postgres.TxRunner{Pool: tx}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now),
				IdentityNumbers: testIdentityProtector(t), Users: newMemUsers(), Facilities: sampleFacilities{},
				Parties: leasing.PartyStore{Pool: pool}, Properties: leasing.PropertyStore{Pool: pool},
				Rooms: leasing.RoomStore{Pool: pool}, Leases: leasing.LeaseStore{Pool: pool},
			})
			if err != nil {
				t.Fatal(err)
			}
			s := contractServer{handler: h}
			before := leaseAuditStart(t, tx)
			r := newTenantRequest(in, asStaff, in.RoomID, passportTenant(tc.raw))
			req, rec := s.send(r)
			id := rec.Header().Get("X-Request-Id")
			if id == "" || !bytes.Contains(access.Bytes(), []byte(id)) || tc.status == 500 && !bytes.Contains(problems.Bytes(), []byte(id)) {
				t.Error("missing request log")
			}
			secrets := []string{tc.raw, tc.normalized}
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if tc.status == 201 {
				lease := newTenantResult(t, rec, in)
				ciphertext, lookup := storedIdentity(t, tx, lease.TenantID, "passport", tc.normalized)
				secrets = append(secrets, string(ciphertext), string(lookup))
				checkNewTenantAudit(t, tx, before, lease.ID)
			} else {
				if decodeProblem(t, rec).Code != tc.code {
					t.Errorf("want error %s", tc.code)
				}
				checkNewPartyCount(t, tx, 0)
				checkLeaseCounts(t, tx, in.RoomID, 0, 0)
			}
			var audits, results string
			err = tx.QueryRow(ctx, `SELECT coalesce(json_agg(a)::text,'[]'),
				(SELECT coalesce(json_agg(k)::text,'[]') FROM platform_idempotency_key k WHERE key=$2)
				FROM platform_audit_log a WHERE id > $1`, before, r.idempotencyKey).Scan(&audits, &results)
			if err != nil {
				t.Fatal(err)
			}
			if tc.status != 201 && audits != "[]" {
				t.Error("failed creation wrote an audit")
			}
			rejectIdentityLeaks(t, access.String()+problems.String(), secrets...)
			rejectIdentityLeaks(t, req.URL.String()+fmt.Sprint(rec.Header())+rec.Body.String(), secrets...)
			rejectIdentityLeaks(t, audits+results, secrets...)
		})
	}
}

func TestLEASE_036_ConcurrentNewTenant(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	// Use distinct properties so the second transaction can reach the unique
	// identity index without waiting for the first property's row lock.
	first := managedRoomProperty(t, pool)
	if _, err := pool.Exec(ctx, "UPDATE leasing_property SET name='山景' WHERE id=$1", first); err != nil {
		t.Fatal(err)
	}
	second := managedRoomProperty(t, pool)
	s := facilityServer(t, pool, pool)
	room := func(property string) string {
		t.Helper()
		r := createRoom(asStaff, "room-"+property, property, "101", "suite")
		return roomResponse(t, s, r, 201).Id.String()
	}
	a, b := room(first), room(second)
	tenant := passportTenant(tenantPassport(a))
	tenant["name"] = a
	// managedRoomProperty removes rooms, properties and landlords after this cleanup.
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, `DELETE FROM leasing_charge WHERE lease_id IN
			(SELECT id FROM leasing_lease WHERE room_id IN ($1,$2))`, a, b); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM leasing_lease WHERE room_id IN ($1,$2)", a, b); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, "DELETE FROM leasing_party WHERE name=$1", a); err != nil {
			t.Error(err)
		}
	})
	before := leaseAuditStart(t, pool)
	r1 := newTenantRequest(monthlyLease(a), asStaff, "lease-"+a, tenant)
	r2 := newTenantRequest(monthlyLease(b), asAdmin, "lease-"+b, tenant)
	rec := runBlockedPropertyRequest(t, ctx, pool, r1, r2, 201, "")
	wantIdentityError(t, rec, 409, newTenantTaken)
	var parties, leases int
	var leaseID string
	err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_party WHERE name=$1), count(*),
		coalesce(max(l.id::text) FILTER (WHERE room_id=$2 AND p.name=$1),'')
		FROM leasing_lease l JOIN leasing_party p ON p.id=l.tenant_id WHERE room_id IN ($2,$3)`,
		a, a, b).Scan(&parties, &leases, &leaseID)
	if err != nil || parties != 1 || leases != 1 || leaseID == "" {
		t.Fatalf("parties = %d, leases = %d, lease ID = %q, %v, want one matching pair", parties, leases, leaseID, err)
	}
	checkNewTenantAudit(t, pool, before, leaseID)
}
