package domain

import (
	"strings"
	"testing"
)

func TestLEASE_009_PropertyShortName(t *testing.T) {
	longest := "Ri　ver " + strings.Repeat("𠮷", 3)
	for _, tc := range []struct{ input, want string }{
		{"", ""},
		{" 　 ", ""},
		{" 　" + longest + "　 ", longest},
		{"\t河岸\t", "\t河岸\t"},
	} {
		got, err := ValidatePropertyShortName(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("shortName %q = %q, %v, want %q", tc.input, got, err, tc.want)
		}
	}
	for _, tc := range []struct{ input, code, message string }{
		{"甲\x00乙", "leasing.property_short_name_invalid", "物業簡稱含有無法使用的字元"},
		{"　" + longest + "甲 ", "leasing.property_short_name_too_long", "物業簡稱最多 10 個字"},
	} {
		_, err := ValidatePropertyShortName(tc.input)
		wantPropertyValidationError(t, err, "shortName", tc.code, tc.message)
	}
}

func TestLEASE_011_PropertyNotes(t *testing.T) {
	longest := " \n" + strings.Repeat("🏠", 1996) + "\n "
	for _, field := range []string{"facilityNote", "note"} {
		t.Run(field, func(t *testing.T) {
			for _, tc := range []struct{ input, want string }{
				{"", ""}, {"  ", ""}, {"\n\n", ""}, {" \n ", ""}, {longest, longest},
			} {
				got, err := ValidatePropertyNote(field, tc.input)
				if err != nil || got != tc.want {
					t.Errorf("%s = %q, %v, want %q", field, got, err, tc.want)
				}
			}
			for _, tc := range []struct{ input, code, message string }{
				{"甲\x00乙", "leasing.property_note_invalid", "備註含有無法使用的字元"},
				{longest + " ", "leasing.property_note_too_long", "備註最多 2,000 個字"},
			} {
				_, err := ValidatePropertyNote(field, tc.input)
				wantPropertyValidationError(t, err, field, tc.code, tc.message)
			}
		})
	}
}
