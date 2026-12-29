//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/infrastructure/postgres"
)

func tenantPassport(id string) string {
	return "TEST" + strings.ToUpper(id[24:])
}

func setTenantDetails(t *testing.T, db postgres.DBTX, id string) {
	t.Helper()
	addPropertyPhone(t, db, id)
	p := testIdentityProtector(t)
	number := tenantPassport(id)
	ciphertext, err := p.Encrypt(number)
	if err != nil {
		t.Fatal(err)
	}
	lookup, err := p.Lookup("passport", number)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(t.Context(), `UPDATE leasing_party
		SET identity_type = 'passport', identity_ciphertext = $2, identity_lookup = $3 WHERE id = $1`,
		id, ciphertext, lookup); err != nil {
		t.Fatal(err)
	}
}

func TestLEASE_034_CreateLeaseMissingDetails(t *testing.T) {
	date := apigen.FieldError{Field: "endDate", Code: "leasing.lease_end_before_start", Message: "到期日不可早於起租日"}
	for _, tc := range []struct {
		name, body string
		badDate    bool
		want       []apigen.FieldError
	}{
		{"phone", removeTenantPhones, false, []apigen.FieldError{leasePhoneRequired}},
		{"identity", clearTenantIdentity, false, []apigen.FieldError{leaseIdentityRequired}},
		{"both", partyBody, false, []apigen.FieldError{leasePhoneRequired, leaseIdentityRequired}},
		{"both and date", partyBody, true, []apigen.FieldError{leasePhoneRequired, leaseIdentityRequired, date}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := leaseFixture(t)
			identityResult(t, s, updateParty(asAdmin, in.TenantID, tc.body), 200)
			if tc.badDate {
				in.EndDate = "2025-12-31"
			}
			before := leaseAuditStart(t, tx)
			req, rec := s.send(in.request(asStaff, in.RoomID))
			loadContract(t).validate(t, req, rec)
			if rec.Code != 422 {
				t.Fatalf("create = %d %s, want 422", rec.Code, rec.Body)
			}
			if len(tc.want) == 1 {
				wantRoomError(t, rec, 422, tc.want[0])
			} else {
				p := decodeProblem(t, rec)
				if p.Errors == nil || len(*p.Errors) != len(tc.want) {
					t.Fatalf("got %s, want %+v", rec.Body, tc.want)
				}
				for _, want := range tc.want {
					if !slices.Contains(*p.Errors, want) {
						t.Errorf("missing %+v in %s", want, rec.Body)
					}
				}
			}
			checkLeaseRefusal(t, tx, rec, in.RoomID, in.RoomID, before)
		})
	}
}

func TestLEASE_034_CreateLeaseWithDetails(t *testing.T) {
	for _, category := range []string{"person", "company"} {
		t.Run(category, func(t *testing.T) {
			tx, s, in := leaseFixture(t)
			if category == "company" {
				body := `{"category":"company","name":"三和","phones":["9"],"identityType":"business_id","identityNumber":"00001274"}`
				identityResult(t, s, updateParty(asAdmin, in.TenantID, body), 200)
			}
			checkStoredLease(t, tx, postLease(t, s, in, asStaff, in.RoomID))
		})
	}
}

func tenantFixture(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	tx, s, in := leaseFixture(t)
	postLease(t, s, in, asStaff, in.RoomID)
	return tx, s
}

func checkTenantDetails(t *testing.T, tx pgx.Tx, id, name, phone, kind, number string) {
	t.Helper()
	storedIdentity(t, tx, id, kind, number)
	var got string
	var phones []string
	err := tx.QueryRow(t.Context(), `SELECT name, ARRAY(SELECT number FROM leasing_party_phone WHERE party_id = $1)
		FROM leasing_party WHERE id = $1`, id).Scan(&got, &phones)
	if err != nil || got != name || !slices.Equal(phones, []string{phone}) {
		t.Errorf("party = %s %v, %v, want %s [%s]", got, phones, err, name, phone)
	}
}

func TestLEASE_034_TenantPartyContract(t *testing.T) {
	for _, tc := range tenantPartyContractCases(inactiveID) {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := tenantFixture(t)
			before := leaseAuditStart(t, tx)
			req, rec := s.send(tc.req)
			loadContract(t).validate(t, req, rec)
			if rec.Code != tc.status {
				t.Fatalf("%s = %d %s, want %d %s", req.Method, rec.Code, rec.Body, tc.status, tc.code)
			}
			tc.check(t, rec.Body.Bytes())
			checkTenantDetails(t, tx, inactiveID, "王明", "9", "passport", tenantPassport(inactiveID))
			var audits int
			err := tx.QueryRow(t.Context(), "SELECT count(*) FROM platform_audit_log WHERE id > $1 AND target_id = $2", before, inactiveID).Scan(&audits)
			if err != nil || audits != 0 {
				t.Errorf("audits for rejected change = %d, %v, want none", audits, err)
			}
		})
	}
}

func TestLEASE_007_LandlordAndTenant(t *testing.T) {
	tx, s := tenantFixture(t)
	if _, err := tx.Exec(t.Context(), "UPDATE leasing_property SET landlord_id = $1 WHERE id = $2", inactiveID, pendingID); err != nil {
		t.Fatal(err)
	}
	t.Run("LEASE-034 remove phones", func(t *testing.T) {
		_, rec := s.send(updateParty(asAdmin, inactiveID, removeTenantPhones))
		wantRoomError(t, rec, 422, partyPhoneRequired())
	})
	t.Run("LEASE-007 delete", func(t *testing.T) {
		_, rec := s.send(deleteParty(asAdmin, inactiveID))
		wantPartyInUse(t, rec)
		checkTenantProblem(apigen.FieldError{Code: "leasing.party_in_use", Message: partyInUseReason})(t, rec.Body.Bytes())
	})
}

func TestLEASE_034_AllowedTenantUpdates(t *testing.T) {
	for _, tc := range []struct{ name, body, party, phone, kind, number string }{
		{"replace number", `{"category":"person","name":"王明","phones":["9"],"identityType":"passport","identityNumber":"TEST42"}`,
			"王明", "9", "passport", "TEST42"},
		{"replace type and number", `{"category":"person","name":"王明","phones":["9"],"identityType":"national_id","identityNumber":"A100001231"}`,
			"王明", "9", "national_id", "A100001231"},
		{"replace phone", `{"category":"person","name":"王明","phones":["8"],"identityType":"passport"}`,
			"王明", "8", "passport", tenantPassport(inactiveID)},
		{"rename and keep number", `{"category":"person","name":"王華","phones":["9"],"identityType":"passport"}`,
			"王華", "9", "passport", tenantPassport(inactiveID)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := tenantFixture(t)
			identityResult(t, s, updateParty(asAdmin, inactiveID, tc.body), 200)
			checkTenantDetails(t, tx, inactiveID, tc.party, tc.phone, tc.kind, tc.number)
		})
	}
}

func TestLEASE_007_TenantBlockedActions(t *testing.T) {
	_, s := tenantFixture(t)
	for _, tc := range []struct {
		name    string
		request contractRequest
	}{
		{"list", contractRequest{method: "GET", path: "/parties", actor: asAdmin}},
		{"view", viewParty(asAdmin, inactiveID)},
		{"find by identity", findPartyByIdentity(asAdmin, "person", "passport", tenantPassport(inactiveID))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(tc.request)
			loadContract(t).validate(t, req, rec)
			if rec.Code != 200 {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
			var item actionResponse
			if tc.name == "list" {
				var page struct{ Items []actionResponse }
				if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				for _, p := range page.Items {
					if p.ID == inactiveID {
						item = p
					}
				}
			} else if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil {
				t.Fatal(err)
			}
			if item.ID != inactiveID {
				t.Fatalf("missing tenant in %s", rec.Body)
			}
			item.check(t, []string{"leasing.party.update", viewIdentityAction},
				blockedAction{"leasing.party.delete", partyHasLease.Message})
		})
	}
}

func TestLEASE_034_UpdateTenantMissingBothDetails(t *testing.T) {
	const phoneOnly = `{"category":"person","name":"王明","phones":["9"]}`
	for _, tc := range []struct {
		name, body, wantName, wantType string
		wantPhones                     []string
		removePhone                    bool
	}{
		{"LEASE-034 rename", `{"category":"person","name":"王華","phones":[]}`, "王華", "", nil, false},
		{"LEASE-034 add phone only", phoneOnly, "王明", "", []string{"9"}, false},
		{"LEASE-034 add identity only", `{"category":"person","name":"王明","phones":[],"identityType":"passport","identityNumber":"TEST42"}`,
			"王明", "passport", nil, false},
		{"LEASE-034 reject removal of added phone", phoneOnly, "王明", "", []string{"9"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := roomTestServer(t)
			// Seed a lease that predates the tenant requirements.
			addLease(t, tx, addRoom(t, tx, pendingID, "101"))
			identityResult(t, s, updateParty(asAdmin, inactiveID, tc.body), 200)
			if tc.removePhone {
				_, rec := s.send(updateParty(asAdmin, inactiveID, partyBody))
				wantRoomError(t, rec, 422, tenantPhoneRequired)
			}

			var name, kind string
			var phones []string
			err := tx.QueryRow(t.Context(), `SELECT name, coalesce(identity_type, ''),
				ARRAY(SELECT number FROM leasing_party_phone WHERE party_id = $1)
				FROM leasing_party WHERE id = $1`, inactiveID).Scan(&name, &kind, &phones)
			if err != nil || name != tc.wantName || kind != tc.wantType || !slices.Equal(phones, tc.wantPhones) {
				t.Fatalf("stored party = %q %q %v, %v, want %q %q %v", name, kind, phones, err, tc.wantName, tc.wantType, tc.wantPhones)
			}
			if tc.wantType != "" {
				storedIdentity(t, tx, inactiveID, tc.wantType, "TEST42")
			}
		})
	}
}
