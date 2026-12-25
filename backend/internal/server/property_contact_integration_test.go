//go:build integration

package server_test

import (
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/platform/infrastructure/postgres"
)

func addPropertyPhone(t *testing.T, db postgres.DBTX, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if _, err := db.Exec(t.Context(), "INSERT INTO leasing_party_phone(party_id, position, number) VALUES ($1, 1, '9')", id); err != nil {
			t.Fatal(err)
		}
	}
}

func withPropertyContact(t *testing.T, r contractRequest, id string) contractRequest {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal([]byte(r.body), &body); err != nil {
		t.Fatal(err)
	}
	body["contactId"] = id
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r.body = string(data)
	return r
}

func TestLEASE_012_NoSeparateContact(t *testing.T) {
	for _, name := range []string{"omitted", "same as landlord"} {
		t.Run(name, func(t *testing.T) {
			tx, s := propertyTestServer(t)
			addPropertyPhone(t, tx, adminID)
			r := createProperty(asStaff, "default", "河岸", "一號", adminID)
			if name == "same as landlord" {
				r = withPropertyContact(t, r, adminID)
			}
			req, rec := s.send(r)
			var item map[string]json.RawMessage
			if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &item) != nil {
				t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
			}
			loadContract(t).validate(t, req, rec)
			if _, present := item["contact"]; present {
				t.Errorf("contact must be omitted: %s", rec.Body)
			}
			var matches bool
			err := tx.QueryRow(t.Context(), `SELECT landlord_id = $1 AND contact_id IS NULL
				FROM leasing_property WHERE name = '河岸'`, adminID).Scan(&matches)
			if err != nil || !matches {
				t.Errorf("want landlord only, got match = %t, %v", matches, err)
			}
		})
	}
}

func TestLEASE_012_SharedLandlordAndContact(t *testing.T) {
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, inactiveID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_party_phone(party_id, position, number)
		VALUES ($1, 2, '02-123#4'), ($1, 3, '7'), ($1, 1, '7')`, adminID); err != nil {
		t.Fatal(err)
	}
	c := loadContract(t)
	for key, name := range map[string]string{"river": "河岸", "park": "公園"} {
		r := createProperty(asStaff, key, name, "一號", inactiveID)
		req, rec := s.send(withPropertyContact(t, r, adminID))
		var item struct{ Landlord, Contact apigen.PropertyParty }
		if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &item) != nil {
			t.Fatalf("create %s = %d %s, want 201", name, rec.Code, rec.Body)
		}
		c.validate(t, req, rec)
		p := item.Contact
		if item.Landlord.Id.String() != inactiveID || p.Id.String() != adminID || p.Name != "三和置業" ||
			p.Category != "company" || !slices.Equal(p.Phones, []string{"7", "02-123#4", "7"}) {
			t.Errorf("unexpected landlord or contact: %s", rec.Body)
		}
	}
	var count int
	err := tx.QueryRow(t.Context(), `SELECT count(*) FROM leasing_property
		WHERE landlord_id = $1 AND contact_id = $2 AND name IN ('河岸', '公園')`, inactiveID, adminID).Scan(&count)
	if err != nil || count != 2 {
		t.Errorf("stored properties sharing both parties = %d, %v, want 2", count, err)
	}
}

func TestLEASE_012_UnknownContact(t *testing.T) {
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID)
	r := createProperty(asStaff, "unknown", "河岸", "一號", adminID)
	req, rec := s.send(withPropertyContact(t, r, unknownID))
	wantPropertyError(t, rec, 422, apigen.FieldError{
		Field: "contactId", Code: "leasing.property_party_unknown", Message: "找不到這位客戶，請重新選擇",
	})
	loadContract(t).validate(t, req, rec)
}

func propertyPhoneRequired(field string) apigen.FieldError {
	return apigen.FieldError{Field: field, Code: "leasing.property_party_phone_required", Message: "房東與聯絡人至少要有一筆電話"}
}

func partyPhoneRequired() apigen.FieldError {
	return apigen.FieldError{Field: "phones", Code: "leasing.party_phone_required", Message: "這位客戶是物業的房東或聯絡人，至少要留一筆電話"}
}

func TestLEASE_006_PropertyRequiresPhones(t *testing.T) {
	landlord, contact := propertyPhoneRequired("landlordId"), propertyPhoneRequired("contactId")
	for _, tc := range []struct {
		name, contactID, withPhone string
		want                       []apigen.FieldError
	}{
		{"landlord alone", "", "", []apigen.FieldError{landlord}},
		{"landlord", inactiveID, inactiveID, []apigen.FieldError{landlord}},
		{"contact", inactiveID, adminID, []apigen.FieldError{contact}},
		{"both", inactiveID, "", []apigen.FieldError{landlord, contact}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := propertyTestServer(t)
			if tc.withPhone != "" {
				addPropertyPhone(t, tx, tc.withPhone)
			}
			r := createProperty(asStaff, "phones", "河岸", "一號", adminID)
			if tc.contactID != "" {
				r = withPropertyContact(t, r, tc.contactID)
			}
			req, rec := s.send(r)
			wantPropertyFieldErrors(t, rec, 422, tc.want...)
			loadContract(t).validate(t, req, rec)
			propertyList(t, s, "", 0)
		})
	}
}

func TestLEASE_006_AssignedPartyMustKeepPhone(t *testing.T) {
	for _, status := range []string{"managed", "ended"} {
		for role, id := range map[string]string{"landlord": adminID, "contact": inactiveID} {
			t.Run(status+"/"+role, func(t *testing.T) {
				tx, s := propertyTestServer(t)
				addPropertyPhone(t, tx, adminID, inactiveID)
				_, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(name, address, landlord_id, contact_id, status)
					VALUES ('河岸', '一號', $1, $2, $3)`, adminID, inactiveID, status)
				if err != nil {
					t.Fatal(err)
				}
				_, rec := s.send(updateParty(asStaff, id, `{"category":"person","name":"王明","phones":["8"]}`))
				checkParty(t, rec, asStaff, id, "person", "王明", "8")
				req, rec := s.send(updateParty(asStaff, id, partyBody))
				wantPropertyError(t, rec, 422, partyPhoneRequired())
				loadContract(t).validate(t, req, rec)
				_, rec = s.send(viewParty(asAdmin, id))
				var item apigen.Party
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Id.String() != id ||
					item.Category != "person" || item.Name != "王明" || item.Phones == nil || !slices.Equal(item.Phones, []string{"8"}) {
					t.Fatalf("got %d %s, want %s person 王明 with phone 8", rec.Code, rec.Body, id)
				}
				want := []apigen.BlockedAction{{Action: "leasing.party.delete", Reason: partyInUseReason}}
				if !slices.Equal(item.AllowedActions, []string{"leasing.party.update"}) || !slices.Equal(item.BlockedActions, want) {
					t.Errorf("want only update allowed and delete blocked with %q, got %s", partyInUseReason, rec.Body)
				}
			})
		}
	}
}

func TestLEASE_006_UnassignedPartyCanRemoveAllPhones(t *testing.T) {
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID, inactiveID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(name, address, landlord_id)
		VALUES ('河岸', '一號', $1)`, adminID); err != nil {
		t.Fatal(err)
	}
	_, rec := s.send(updateParty(asStaff, inactiveID, partyBody))
	checkParty(t, rec, asStaff, inactiveID, "person", "王明")
	_, rec = s.send(viewParty(asAdmin, inactiveID))
	checkParty(t, rec, asAdmin, inactiveID, "person", "王明")
}
