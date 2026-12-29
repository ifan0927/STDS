package domain_test

import (
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_034_TenantErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		name, id, message string
		kind              platform.Kind
	}{
		{"LEASE-034 missing phone", "leasing.lease_tenant_phone_required", "此客戶沒有電話，請先補上客戶資料", platform.KindInvalid},
		{"LEASE-034 missing identity", "leasing.lease_tenant_identity_required", "此客戶沒有證號，請先補上客戶資料", platform.KindInvalid},
		{"LEASE-034 remove phones", "leasing.party_tenant_phone_required", "這位客戶有租約，至少要留一筆電話", platform.KindInvalid},
		{"LEASE-034 clear identity", "leasing.party_tenant_identity_required", "這位客戶有租約，不能清除證號", platform.KindInvalid},
		{"LEASE-007 delete tenant", "leasing.party_has_lease", "這位客戶有租約，不能刪除", platform.KindConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, code := range platform.RegisteredCodes() {
				if code.ID() == tc.id {
					if code.Kind() != tc.kind || code.Message() != tc.message {
						t.Errorf("%s = %v %q, want %v %q", tc.id, code.Kind(), code.Message(), tc.kind, tc.message)
					}
					return
				}
			}
			t.Errorf("unregistered code %s", tc.id)
		})
	}
}

func TestLEASE_034_TenantIdentityUpdates(t *testing.T) {
	for _, tc := range []struct{ name, kind, number, want string }{
		{"keep existing number", "passport", "", ""},
		{"replace number", "passport", "test42", "TEST42"},
		{"replace type and number", "national_id", "A100001231", "A100001231"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			number, err := domain.ValidatePartyIdentityUpdate(domain.Person, "passport", tc.kind, tc.number)
			if err != nil || number != tc.want {
				t.Errorf("identity update = %q, %v, want %q without error", number, err, tc.want)
			}
		})
	}
}
