package server_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/application/usecase"
)

func (s sampleProperties) LockPropertyByID(ctx context.Context, id string) (leasing.Property, error) {
	return s.PropertyByID(ctx, id)
}

func (sampleProperties) UpdateProperty(context.Context, leasing.Property) error {
	return nil
}

func updateProperty(actor, id, name, address, landlordID string) contractRequest {
	r := createProperty(actor, "", name, address, landlordID)
	r.method, r.path = "PUT", "/properties/"+id
	return r
}

func TestUpdatePropertyPermissionAndMe(t *testing.T) {
	const action = "leasing.property.update"
	if usecase.Matrix()[action].Audit != usecase.Audited {
		t.Errorf("%s must be audited", action)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		actor string
		roles []usecase.Role
		want  bool
	}{
		{asAdmin, []usecase.Role{usecase.RoleAdmin}, true},
		{asStaff, []usecase.Role{usecase.RoleLeasingStaff}, true},
		{activeID + ":scrivener_staff", []usecase.Role{usecase.RoleScrivenerStaff}, false},
		{pendingID + ":", nil, false},
	} {
		if usecase.Allowed(usecase.Actor{UserID: activeID, Roles: tc.roles}, action) != tc.want {
			t.Errorf("%s for %v: want allowed = %t", action, tc.roles, tc.want)
		}
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != tc.want {
			t.Errorf("/me as %s = %d %s, want %s present = %t", tc.actor, rec.Code, rec.Body, action, tc.want)
		}
	}
}

func TestUpdatePropertyValidation(t *testing.T) {
	c := loadContract(t)
	longNote := strings.Repeat("註", 2001)
	for _, tc := range []struct {
		test, field string
		limit       int
	}{
		{"LEASE-008 name", "name", 50},
		{"LEASE-009 short name", "shortName", 10},
		{"LEASE-010 address", "address", 100},
	} {
		t.Run(tc.test, func(t *testing.T) {
			// A domain error on note must not leak into the contract failure.
			body := map[string]string{"name": "河岸", "address": "一號", "landlordId": adminID, "note": longNote}
			body[tc.field] = strings.Repeat("樓", tc.limit+1)
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			r := contractRequest{method: "PUT", path: "/properties/" + activeID, actor: asStaff, body: string(data)}
			req, rec := newContractServer(t).send(r)
			c.validate(t, req, rec)
			wantPropertyFieldErrors(t, rec, 422, apigen.FieldError{
				Field: tc.field, Code: "platform.invalid_request", Message: "請求內容格式不正確",
			})
		})
	}
	t.Run("LEASE-011 both notes over the domain limit", func(t *testing.T) {
		r := updateProperty(asStaff, activeID, " 　 ", " 　 ", adminID)
		d := propertyDetails{shortName: "河\x00岸", facilityNote: longNote, note: longNote}
		req, rec := newContractServer(t).send(d.withRequest(t, r))
		c.validate(t, req, rec)
		wantPropertyFieldErrors(t, rec, 422,
			apigen.FieldError{Field: "name", Code: "leasing.property_name_required", Message: "請輸入物業名稱"},
			apigen.FieldError{Field: "address", Code: "leasing.property_address_required", Message: "請輸入物業地址"},
			apigen.FieldError{Field: "shortName", Code: "leasing.property_short_name_invalid", Message: "物業簡稱含有無法使用的字元"},
			apigen.FieldError{Field: "facilityNote", Code: "leasing.property_note_too_long", Message: "備註最多 2,000 個字"},
			apigen.FieldError{Field: "note", Code: "leasing.property_note_too_long", Message: "備註最多 2,000 個字"})
	})
}
