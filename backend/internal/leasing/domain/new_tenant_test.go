package domain_test

import (
	"slices"
	"testing"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_036_NewTenantContact(t *testing.T) {
	phone := []string{"123"}
	required := platform.AtField(domain.ErrPartyIdentityRequired, "identityNumber")
	missingType := platform.AtField(platform.ErrInvalidRequest, "identityType")
	noPhone := platform.Error{Field: "phones"}
	for _, tc := range []struct {
		name        string
		phones      []string
		kind        string
		identityErr *platform.Error
		want        []platform.Error
	}{
		{"complete", phone, "passport", nil, nil},
		{"missing phone", nil, "passport", nil, []platform.Error{noPhone}},
		{"missing identity", phone, "", nil, []platform.Error{*required}},
		{"missing both", []string{}, "", nil, []platform.Error{noPhone, *required}},
		{"number already reported missing", phone, "passport", required, []platform.Error{*required}},
		{"number without type", phone, "", missingType, []platform.Error{*missingType}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.ValidateNewTenantContact(tc.phones, tc.kind, tc.identityErr)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %d contact errors", got, len(tc.want))
			}
			for _, want := range tc.want {
				if !slices.ContainsFunc(got, func(e *platform.Error) bool {
					if want.Field == "phones" {
						return e.Field == want.Field && e.Code.Kind() == platform.KindInvalid &&
							e.Code.ID() == "leasing.new_tenant_phone_required" && e.Code.Message() == "請填寫電話"
					}
					return *e == want
				}) {
					t.Errorf("missing error on %s in %v", want.Field, got)
				}
			}
		})
	}
}
