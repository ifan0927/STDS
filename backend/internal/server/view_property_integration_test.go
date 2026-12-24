//go:build integration

package server_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func TestViewPropertyMatchesCreateAndList(t *testing.T) {
	tx, s := propertyTestServer(t)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_party_phone(party_id, position, number)
		VALUES ($1, 2, '02-123#4'), ($2, 2, '3'), ($1, 3, '9'), ($2, 1, '8'), ($1, 1, '9')`, adminID, inactiveID); err != nil {
		t.Fatal(err)
	}
	r := createProperty(asStaff, "river", "河岸大樓", "一號", adminID)
	d := propertyDetails{shortName: "河岸", facilityNote: " 床\n", note: "二樓"}
	_, created := s.send(withPropertyContact(t, d.withRequest(t, r), inactiveID))
	var want apigen.Property
	if created.Code != 201 || json.Unmarshal(created.Body.Bytes(), &want) != nil {
		t.Fatalf("create = %d %s", created.Code, created.Body)
	}
	req, rec := s.send(viewProperty(asStaff, want.Id.String()))
	loadContract(t).validate(t, req, rec)
	var got apigen.Property
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("view = %d %s, want 200 with creation response %s", rec.Code, rec.Body, created.Body)
	}
	if !slices.Equal(got.Landlord.Phones, []string{"9", "02-123#4", "9"}) ||
		got.Contact == nil || !slices.Equal(got.Contact.Phones, []string{"8", "3"}) {
		t.Errorf("wrong phone order or missing numbers: %s", rec.Body)
	}
	item := propertyList(t, s, "", 1, "河岸").Items[0]
	if item.Id != got.Id || got.AllowedActions == nil || !slices.Equal(got.AllowedActions, item.AllowedActions) {
		t.Errorf("view = %s, want same ID and update action as list item %+v", rec.Body, item)
	}
	var n int
	if err := tx.QueryRow(t.Context(), "SELECT count(*) FROM platform_audit_log WHERE action = 'leasing.property.view'").Scan(&n); err != nil || n != 0 {
		t.Errorf("view audits = %d, %v, want none", n, err)
	}
}

func TestViewPropertyDefaults(t *testing.T) {
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, address, landlord_id)
		VALUES ($1, '河岸', '一號', $2)`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	req, rec := s.send(viewProperty(asAdmin, activeID))
	loadContract(t).validate(t, req, rec)
	var body map[string]any
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("view = %d %s", rec.Code, rec.Body)
	}
	t.Run("no separate contact", func(t *testing.T) {
		if _, present := body["contact"]; present {
			t.Errorf("contact must be omitted: %s", rec.Body)
		}
	})
	for _, field := range []string{"shortName", "facilityNote", "note"} {
		t.Run(field, func(t *testing.T) {
			if body[field] != "" {
				t.Errorf("%s must be an empty string: %s", field, rec.Body)
			}
		})
	}
	if body["displayName"] != "河岸" {
		t.Errorf("displayName must fall back to name: %s", rec.Body)
	}
}

func TestViewEndedProperty(t *testing.T) {
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, address, landlord_id, status)
		VALUES ($1, '河岸', '一號', $2, 'ended')`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	req, rec := s.send(viewProperty(asStaff, activeID))
	loadContract(t).validate(t, req, rec)
	var got apigen.Property
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Id.String() != activeID || got.Status != "ended" {
		t.Errorf("view = %d %s, want 200 with ended property", rec.Code, rec.Body)
	}
}

func TestViewPropertyNotFound(t *testing.T) {
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, address, landlord_id)
		VALUES ($1, '河岸', '一號', $2)`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	req, rec := s.send(viewProperty(asStaff, unknownID))
	loadContract(t).validate(t, req, rec)
	p := decodeProblem(t, rec)
	if rec.Code != 404 || p.Code != "leasing.property_not_found" || p.Title != "找不到此物業" {
		t.Errorf("view = %d %s, want 404 leasing.property_not_found", rec.Code, rec.Body)
	}
}
