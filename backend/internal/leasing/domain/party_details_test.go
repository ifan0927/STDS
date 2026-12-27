package domain_test

import (
	"strings"
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_028_OptionalPartyDetails(t *testing.T) {
	now := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	address, job, contact := strings.Repeat("址", 100), strings.Repeat("職", 50), strings.Repeat("人", 100)
	for _, tc := range []struct {
		category domain.PartyCategory
		in, want domain.PartyDetails
	}{
		{domain.Person, domain.PartyDetails{}, domain.PartyDetails{}},
		{domain.Company, domain.PartyDetails{}, domain.PartyDetails{}},
		{domain.Person, domain.PartyDetails{RegisteredAddress: " 　", Occupation: "　 ", EmergencyContact: " 　 "}, domain.PartyDetails{}},
		{domain.Person, domain.PartyDetails{
			RegisteredAddress: " 　" + address + "　 ", Occupation: "　 " + job + " 　", EmergencyContact: " 　" + contact + "　 ",
		}, domain.PartyDetails{RegisteredAddress: address, Occupation: job, EmergencyContact: contact}},
		{domain.Company, domain.PartyDetails{EmergencyContact: "　 總機 000　分機 1 　"}, domain.PartyDetails{EmergencyContact: "總機 000　分機 1"}},
	} {
		got, err := domain.ValidatePartyDetails(tc.category, tc.in, now)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %+v, %v, want %+v", tc.category, got, err, tc.want)
		}
	}
}

func wantPartyDetailError(t *testing.T, err error, field, code, message string) {
	t.Helper()
	errs := platform.AsErrors(err)
	if len(errs) != 1 || errs[0].Field != field || errs[0].Code.Kind() != platform.KindInvalid ||
		errs[0].Code.ID() != code || errs[0].Code.Message() != message {
		t.Errorf("got %v, want %s on %s (%s)", err, code, field, message)
	}
}

func TestLEASE_028_BirthDateInTaipei(t *testing.T) {
	// The same birthday changes from tomorrow to today at 16:00 UTC.
	midnight := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC)
	dec31 := domain.Date{Year: 2026, Month: time.December, Day: 31}
	jan1 := domain.Date{Year: 2027, Month: time.January, Day: 1}
	jan2 := domain.Date{Year: 2027, Month: time.January, Day: 2}
	for _, tc := range []struct {
		now             time.Time
		today, tomorrow domain.Date
	}{
		{midnight.Add(-time.Second), dec31, jan1},
		{midnight, jan1, jan2},
	} {
		got, err := domain.ValidatePartyDetails(domain.Person, domain.PartyDetails{BirthDate: &tc.today}, tc.now)
		if err != nil || got.BirthDate == nil || *got.BirthDate != tc.today {
			t.Errorf("at %v: today's birthday = %v, %v", tc.now, got.BirthDate, err)
		}
		_, err = domain.ValidatePartyDetails(domain.Person, domain.PartyDetails{BirthDate: &tc.tomorrow}, tc.now)
		wantPartyDetailError(t, err, "birthDate", "leasing.party_birth_date_in_future", "生日不可晚於今天")
	}
}

func TestLEASE_028_PersonOnly(t *testing.T) {
	now := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	for field, in := range map[string]domain.PartyDetails{
		"birthDate":         {BirthDate: &domain.Date{Year: 2000, Month: time.February, Day: 29}},
		"registeredAddress": {RegisteredAddress: "測試路"},
		"occupation":        {Occupation: "設計師"},
	} {
		_, err := domain.ValidatePartyDetails(domain.Company, in, now)
		wantPartyDetailError(t, err, field, "leasing.party_person_only", "只有個人客戶可以填寫此欄位")
	}
}

func TestLEASE_028_PartyTextLimits(t *testing.T) {
	now := time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		in                   domain.PartyDetails
		field, code, message string
	}{
		{domain.PartyDetails{RegisteredAddress: strings.Repeat("址", 101)}, "registeredAddress", "leasing.party_registered_address_too_long", "戶籍地址最多 100 個字"},
		{domain.PartyDetails{Occupation: strings.Repeat("職", 51)}, "occupation", "leasing.party_occupation_too_long", "職業最多 50 個字"},
		{domain.PartyDetails{EmergencyContact: strings.Repeat("人", 101)}, "emergencyContact", "leasing.party_emergency_contact_too_long", "緊急聯絡人最多 100 個字"},
	} {
		_, err := domain.ValidatePartyDetails(domain.Person, tc.in, now)
		wantPartyDetailError(t, err, tc.field, tc.code, tc.message)
	}
}
