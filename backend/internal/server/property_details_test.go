package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

type propertyDetails struct {
	shortName, facilityNote, note string
}

func (d propertyDetails) withRequest(t *testing.T, r contractRequest) contractRequest {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal([]byte(r.body), &body); err != nil {
		t.Fatal(err)
	}
	body["shortName"], body["facilityNote"], body["note"] = d.shortName, d.facilityNote, d.note
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r.body = string(data)
	return r
}

func (d propertyDetails) checkResponse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var got map[string]any
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	for field, want := range map[string]string{"shortName": d.shortName, "facilityNote": d.facilityNote, "note": d.note} {
		if got[field] != want {
			t.Errorf("%s = %v, want %q", field, got[field], want)
		}
	}
}

func TestLEASE_009_CreatePropertyDisplayName(t *testing.T) {
	c := loadContract(t)
	longest := "Ri Ver" + strings.Repeat("樓", 4)
	for _, tc := range []struct {
		test    string
		input   *propertyDetails
		want    propertyDetails
		display string
	}{
		{"omitted", nil, propertyDetails{}, "河岸"},
		{"empty", &propertyDetails{}, propertyDetails{}, "河岸"},
		{"spaces", &propertyDetails{shortName: " 　 "}, propertyDetails{}, "河岸"},
		{"trimmed", &propertyDetails{" 　" + longest + "　 ", " 床\n", "\n窗 "}, propertyDetails{longest, " 床\n", "\n窗 "}, longest},
	} {
		t.Run(tc.test, func(t *testing.T) {
			r := createProperty(asStaff, "display", "河岸", "一號", adminID)
			if tc.input != nil {
				r = tc.input.withRequest(t, r)
			}
			req, rec := newContractServer(t).send(r)
			c.validate(t, req, rec)
			tc.want.checkResponse(t, rec)
			var item apigen.Property
			if json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Name != "河岸" || item.DisplayName != tc.display {
				t.Errorf("got %s, want name 河岸 and displayName %q", rec.Body, tc.display)
			}
		})
	}
}

func wantPropertyFieldErrors(t *testing.T, rec *httptest.ResponseRecorder, status int, want ...apigen.FieldError) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("got %d %s, want %d", rec.Code, rec.Body, status)
	}
	p := decodeProblem(t, rec)
	if p.Errors == nil || len(*p.Errors) != len(want) || p.Code != (*p.Errors)[0].Code {
		t.Fatalf("got %s, want errors %v", rec.Body, want)
	}
	for _, e := range want {
		if !slices.Contains(*p.Errors, e) {
			t.Errorf("missing %v in %s", e, rec.Body)
		}
	}
}

func TestPropertyDetailsValidation(t *testing.T) {
	c := loadContract(t)
	tooLong := strings.Repeat("註", 2001)
	invalidShort := apigen.FieldError{Field: "shortName", Code: "leasing.property_short_name_invalid", Message: "物業簡稱含有無法使用的字元"}
	for _, tc := range []struct {
		test  string
		input propertyDetails
		want  apigen.FieldError
	}{
		{"LEASE-009 too long", propertyDetails{shortName: " 　" + strings.Repeat("樓", 11) + "　 "},
			apigen.FieldError{Field: "shortName", Code: "platform.invalid_request", Message: "請求內容格式不正確"}},
		{"LEASE-009 invalid", propertyDetails{shortName: "河\x00岸"}, invalidShort},
		{"LEASE-011 facility too long", propertyDetails{facilityNote: tooLong},
			apigen.FieldError{Field: "facilityNote", Code: "leasing.property_note_too_long", Message: "備註最多 2,000 個字"}},
		{"LEASE-011 note too long", propertyDetails{note: tooLong},
			apigen.FieldError{Field: "note", Code: "leasing.property_note_too_long", Message: "備註最多 2,000 個字"}},
		{"LEASE-011 invalid facility", propertyDetails{facilityNote: "床\x00墊"},
			apigen.FieldError{Field: "facilityNote", Code: "leasing.property_note_invalid", Message: "備註含有無法使用的字元"}},
		{"LEASE-011 invalid note", propertyDetails{note: "房\x00間"},
			apigen.FieldError{Field: "note", Code: "leasing.property_note_invalid", Message: "備註含有無法使用的字元"}},
	} {
		t.Run(tc.test, func(t *testing.T) {
			r := createProperty(asStaff, "invalid", "河岸", "一號", adminID)
			req, rec := newContractServer(t).send(tc.input.withRequest(t, r))
			c.validate(t, req, rec)
			wantPropertyFieldErrors(t, rec, 422, tc.want)
		})
	}
	t.Run("LEASE-011 all invalid fields", func(t *testing.T) {
		r := createProperty(asStaff, "all", " 　", "一\x00號", adminID)
		d := propertyDetails{"河\x00岸", tooLong, "甲\x00乙"}
		req, rec := newContractServer(t).send(d.withRequest(t, r))
		c.validate(t, req, rec)
		wantPropertyFieldErrors(t, rec, 422,
			apigen.FieldError{Field: "name", Code: "leasing.property_name_required", Message: "請輸入物業名稱"},
			apigen.FieldError{Field: "address", Code: "leasing.property_address_invalid", Message: "物業地址含有無法使用的字元"},
			invalidShort,
			apigen.FieldError{Field: "facilityNote", Code: "leasing.property_note_too_long", Message: "備註最多 2,000 個字"},
			apigen.FieldError{Field: "note", Code: "leasing.property_note_invalid", Message: "備註含有無法使用的字元"})
	})
}
