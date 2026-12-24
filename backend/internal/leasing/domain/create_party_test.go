package domain

import (
	"slices"
	"strings"
	"testing"

	platform "stds/backend/internal/platform/domain"
)

func TestLEASE_004_PartyCategoryAndName(t *testing.T) {
	longest := strings.Repeat("名", 50)
	for _, tc := range []struct {
		category PartyCategory
		name     string
	}{
		{Person, longest},
		{Company, "三 和　公司"},
	} {
		name, phones, err := ValidateNewParty(tc.category, " 　"+tc.name+"　 ", []string{})
		if err != nil || name != tc.name || len(phones) != 0 {
			t.Errorf("%s: got %q, %q, %v, want %q without phones", tc.category, name, phones, err, tc.name)
		}
	}
	for _, tc := range []struct {
		category          PartyCategory
		name, field, code string
	}{
		{"", "三和", "category", "platform.invalid_request"},
		{"other", "三和", "category", "platform.invalid_request"},
		{Person, "", "name", "leasing.party_name_required"},
		{Company, " 　 ", "name", "leasing.party_name_required"},
		{Person, "　" + longest + "甲 ", "name", "leasing.party_name_too_long"},
		{Company, "三\x00和", "name", "leasing.party_name_invalid"},
	} {
		_, _, err := ValidateNewParty(tc.category, tc.name, nil)
		errs := platform.AsErrors(err)
		if len(errs) != 1 || errs[0].Field != tc.field || errs[0].Code.ID() != tc.code {
			t.Errorf("(%q, %q): got %v, want %s on %s", tc.category, tc.name, err, tc.code, tc.field)
		}
	}
}

func TestLEASE_005_PartyPhones(t *testing.T) {
	longest := strings.Repeat("9", 20)
	input := []string{" 　" + longest + "　 ", "　02-123#4 ", "0", "02-123#4", "-#1#-"}
	want := []string{longest, "02-123#4", "0", "02-123#4", "-#1#-"}
	_, got, err := ValidateNewParty(Person, "王明", input)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("phones = %q, %v, want %q", got, err, want)
	}

	for _, number := range []string{"", " 　 ", "-", "#", " -##　", "1x2", "+12", "1 2", "1　2", "１２", longest + "0"} {
		_, _, err := ValidateNewParty(Person, "王明", []string{"9", number, "8"})
		errs := platform.AsErrors(err)
		if len(errs) != 1 || errs[0].Field != "phones[1]" || errs[0].Code.Kind() != platform.KindInvalid {
			t.Errorf("%q: got %v, want invalid phones[1]", number, err)
		}
	}
	_, _, err = ValidateNewParty(Company, "三和", []string{"1", "2", "3", "4", "5", "6"})
	if errs := platform.AsErrors(err); len(errs) != 1 || errs[0].Field != "phones" || errs[0].Code.Kind() != platform.KindInvalid {
		t.Errorf("six numbers: got %v, want invalid phones", err)
	}
}

func TestLEASE_005_AllPartyFieldErrors(t *testing.T) {
	_, _, err := ValidateNewParty("other", "　 ", []string{"9", "　", "4", "-#", "2x"})
	var fields []string
	for _, e := range platform.AsErrors(err) {
		fields = append(fields, e.Field)
	}
	slices.Sort(fields)
	want := []string{"category", "name", "phones[1]", "phones[3]", "phones[4]"}
	if !slices.Equal(fields, want) {
		t.Errorf("got %v, want errors on %v", err, want)
	}
}
