//go:build integration

package server_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

func existingProperty(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, short_name, address, landlord_id)
		VALUES ($1, '河岸大樓', '河岸', '一號', $2)`, pendingID, adminID); err != nil {
		t.Fatal(err)
	}
	return tx, s
}

func savedProperty(t *testing.T, s contractServer, r contractRequest) apigen.Property {
	t.Helper()
	req, rec := s.send(r)
	var got apigen.Property
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("update = %d %s, want 200", rec.Code, rec.Body)
	}
	loadContract(t).validate(t, req, rec)
	_, view := s.send(contractRequest{method: "GET", path: r.path, actor: r.actor})
	var stored apigen.Property
	if view.Code != 200 || json.Unmarshal(view.Body.Bytes(), &stored) != nil || !reflect.DeepEqual(got, stored) {
		t.Fatalf("view = %d %s, want saved property %s", view.Code, view.Body, rec.Body)
	}
	return got
}

func TestUpdatePropertyReplacementAndAudit(t *testing.T) {
	tx, s := existingProperty(t)
	addPropertyPhone(t, tx, inactiveID)
	var before int64
	if err := tx.QueryRow(t.Context(), "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
		t.Fatal(err)
	}
	r := updateProperty(asStaff, pendingID, " 　Park　", " 二號　", inactiveID)
	d := propertyDetails{" 　園　", " 床\n", "\n窗 "}
	got := savedProperty(t, s, withPropertyContact(t, d.withRequest(t, r), adminID))
	if got.Id.String() != pendingID || got.Name != "Park" || got.Address != "二號" || got.ShortName != "園" ||
		got.DisplayName != "園" || got.Note != d.note || got.FacilityNote != d.facilityNote || got.Status != "managed" ||
		got.Landlord.Id.String() != inactiveID || got.Contact == nil || got.Contact.Id.String() != adminID {
		t.Errorf("wrong replacement: %+v", got)
	}
	var total, matching int
	err := tx.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE actor_id = $1
		AND action = 'leasing.property.update' AND target_type = 'property' AND target_id = $2)
		FROM platform_audit_log WHERE id > $3`, activeID, pendingID, before).Scan(&total, &matching)
	if err != nil || total != 1 || matching != 1 {
		t.Errorf("audits = %d, matching = %d, %v, want one audit targeting only the property ID", total, matching, err)
	}

	got = savedProperty(t, s, r)
	if got.ShortName != "" || got.DisplayName != "Park" || got.Note != "" || got.FacilityNote != "" ||
		got.Contact != nil || got.Landlord.Id.String() != inactiveID {
		t.Errorf("omitted fields were not cleared: %+v", got)
	}
	var cleared bool
	err = tx.QueryRow(t.Context(), `SELECT short_name IS NULL AND notes IS NULL AND facility_notes IS NULL AND contact_id IS NULL
		FROM leasing_property WHERE id = $1`, pendingID).Scan(&cleared)
	if err != nil || !cleared {
		t.Errorf("omitted fields must be stored as NULL: %t, %v", cleared, err)
	}
}

func TestUpdatePropertyNames(t *testing.T) {
	for _, tc := range []struct{ test, short string }{
		{"LEASE-008 unchanged names", "河岸"},
		{"LEASE-009 own name as short name", "河岸大樓"},
	} {
		t.Run(tc.test, func(t *testing.T) {
			_, s := existingProperty(t)
			r := updateProperty(asAdmin, pendingID, "河岸大樓", "一號", adminID)
			got := savedProperty(t, s, propertyDetails{shortName: tc.short}.withRequest(t, r))
			if got.Name != "河岸大樓" || got.ShortName != tc.short || got.DisplayName != tc.short {
				t.Errorf("unexpected names: %+v", got)
			}
		})
	}
	for _, tc := range []struct{ test, name, short, field string }{
		{"LEASE-008 another short name", "bANK", "河岸", "name"},
		{"LEASE-009 another name", "河岸大樓", "rIVER", "shortName"},
	} {
		t.Run(tc.test, func(t *testing.T) {
			tx, s := existingProperty(t)
			if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(name, short_name, address, landlord_id, status)
				VALUES ('River', 'Bank', '二號', $1, 'ended')`, adminID); err != nil {
				t.Fatal(err)
			}
			r := updateProperty(asAdmin, pendingID, tc.name, "三號", adminID)
			req, rec := s.send(propertyDetails{shortName: tc.short}.withRequest(t, r))
			wantPropertyError(t, rec, 409, propertyNameConflict(tc.field))
			loadContract(t).validate(t, req, rec)
		})
	}
}

func TestLEASE_012_UpdatePropertyLandlord(t *testing.T) {
	for _, name := range []string{"implicit contact follows", "current contact becomes landlord"} {
		t.Run(name, func(t *testing.T) {
			tx, s := existingProperty(t)
			addPropertyPhone(t, tx, inactiveID)
			r := updateProperty(asStaff, pendingID, "河岸大樓", "一號", inactiveID)
			if name == "current contact becomes landlord" {
				if _, err := tx.Exec(t.Context(), "UPDATE leasing_property SET contact_id = $1 WHERE id = $2", inactiveID, pendingID); err != nil {
					t.Fatal(err)
				}
				r = withPropertyContact(t, r, inactiveID)
			}
			got := savedProperty(t, s, r)
			var matches bool
			err := tx.QueryRow(t.Context(), "SELECT landlord_id = $1 AND contact_id IS NULL FROM leasing_property WHERE id = $2",
				inactiveID, pendingID).Scan(&matches)
			if err != nil || !matches || got.Landlord.Id.String() != inactiveID || got.Contact != nil {
				t.Errorf("want new landlord without separate contact, got %+v, stored match = %t, %v", got, matches, err)
			}
		})
	}
}

func TestUpdatePropertyPartyValidation(t *testing.T) {
	_, s := existingProperty(t)
	r := updateProperty(asStaff, pendingID, "新名稱", "二號", adminID)
	t.Run("LEASE-006 contact without phones", func(t *testing.T) {
		_, rec := s.send(withPropertyContact(t, r, inactiveID))
		wantPropertyError(t, rec, 422, propertyPhoneRequired("contactId"))
	})
	t.Run("LEASE-012 unknown landlord", func(t *testing.T) {
		_, rec := s.send(updateProperty(asStaff, pendingID, "新名稱", "二號", unknownID))
		wantPropertyError(t, rec, 422, apigen.FieldError{
			Field: "landlordId", Code: "leasing.property_party_unknown", Message: "找不到這位客戶，請重新選擇",
		})
	})
	propertyList(t, s, "", 1, "河岸")
}

func TestUpdatePropertyNotFound(t *testing.T) {
	_, s := existingProperty(t)
	req, rec := s.send(updateProperty(asStaff, unknownID, "新名稱", "二號", adminID))
	loadContract(t).validate(t, req, rec)
	checkRefusal(t, rec, 404, domain.ErrPropertyNotFound, false)
}

func TestUpdatePropertyStatusAndActions(t *testing.T) {
	for _, actor := range []string{asStaff, asAdmin} {
		for _, status := range []string{"managed", "ended"} {
			want := []string{"leasing.property.update"}
			switch status {
			case "managed":
				want = append(want, "leasing.property.end", "leasing.room.create")
			case "ended":
				want = append(want, "leasing.property.restore")
			}
			if actor == asAdmin {
				want = append(want, "leasing.property.delete")
			}
			t.Run(actor+"/"+status, func(t *testing.T) {
				tx, s := propertyTestServer(t)
				addPropertyPhone(t, tx, adminID)
				id := pendingID
				if status == "ended" {
					if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, address, landlord_id, status)
						VALUES ($1, '河岸', '一號', $2, 'ended')`, id, adminID); err != nil {
						t.Fatal(err)
					}
				} else {
					_, rec := s.send(createProperty(actor, "actions", "河岸", "一號", adminID))
					var created apigen.Property
					if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &created) != nil || !slices.Equal(created.AllowedActions, want) {
						t.Fatalf("create = %d %s, want actions %v", rec.Code, rec.Body, want)
					}
					id = created.Id.String()
				}
				got := savedProperty(t, s, updateProperty(actor, id, "公園", "二號", adminID))
				if got.Id.String() != id || got.Name != "公園" || string(got.Status) != status || !slices.Equal(got.AllowedActions, want) {
					t.Errorf("update and view = %+v, want status %s and actions %v", got, status, want)
				}
				_, rec := s.send(contractRequest{method: "GET", path: "/properties", actor: actor})
				var page apigen.PropertyList
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 1 ||
					page.Items[0].Id != got.Id || page.Items[0].Status != got.Status || !slices.Equal(page.Items[0].AllowedActions, want) {
					t.Errorf("list = %d %s, want updated property with actions %v", rec.Code, rec.Body, want)
				}
			})
		}
	}
}
