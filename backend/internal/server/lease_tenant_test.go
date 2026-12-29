package server_test

import (
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

const (
	removeTenantPhones  = `{"category":"person","name":"王明","phones":[],"identityType":"passport"}`
	clearTenantIdentity = `{"category":"person","name":"王明","phones":["9"]}`
)

var (
	leasePhoneRequired     = apigen.FieldError{Field: "tenantId", Code: "leasing.lease_tenant_phone_required", Message: "此客戶沒有電話，請先補上客戶資料"}
	leaseIdentityRequired  = apigen.FieldError{Field: "tenantId", Code: "leasing.lease_tenant_identity_required", Message: "此客戶沒有證號，請先補上客戶資料"}
	tenantPhoneRequired    = apigen.FieldError{Field: "phones", Code: "leasing.party_tenant_phone_required", Message: "這位客戶有租約，至少要留一筆電話"}
	tenantIdentityRequired = apigen.FieldError{Field: "identityType", Code: "leasing.party_tenant_identity_required", Message: "這位客戶有租約，不能清除證號"}
	partyHasLease          = apigen.FieldError{Code: "leasing.party_has_lease", Message: "這位客戶有租約，不能刪除"}
)

func leaseForTenant(id string) contractRequest {
	in := monthlyLease(activeID)
	in.TenantID = id
	return in.request(asStaff, "lease-"+id)
}

func checkTenantProblem(want apigen.FieldError) func(*testing.T, []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var p apigen.Problem
		if json.Unmarshal(body, &p) != nil || p.Code != want.Code || p.Title != want.Message {
			t.Fatalf("got %s, want %s (%s)", body, want.Code, want.Message)
		}
		if want.Field == "" {
			if p.Errors != nil {
				t.Errorf("delete must have no field errors: %s", body)
			}
		} else if p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{want}) {
			t.Errorf("got %s, want only %+v", body, want)
		}
		if want.Field == "tenantId" {
			wantLeaseRefused(t, body)
		} else if p.OperationRefused != nil {
			t.Errorf("unkeyed party change must omit operationRefused: %s", body)
		}
	}
}
