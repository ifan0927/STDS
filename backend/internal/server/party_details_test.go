package server_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/apigen"
)

func partyWithDetails(t *testing.T, category string, details map[string]string) string {
	t.Helper()
	body := map[string]any{"category": category, "name": "測試", "phones": []string{}}
	for field, value := range details {
		body[field] = value
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLEASE_028_PartyTextContract(t *testing.T) {
	c := loadContract(t)
	schema := c.spec.Components.Schemas["NewParty"].Value
	for field, limit := range map[string]int{"registeredAddress": 100, "occupation": 50, "emergencyContact": 100} {
		t.Run(field, func(t *testing.T) {
			longest := strings.Repeat("字", limit)
			input := map[string]any{"category": "person", "name": "測試", "phones": []any{}, field: longest}
			if err := schema.VisitJSON(input); err != nil {
				t.Errorf("contract rejected %d characters: %v", limit, err)
			}
			input[field] = longest + "甲"
			if schema.VisitJSON(input) == nil {
				t.Errorf("contract accepted %d characters", limit+1)
			}
		})
	}
}

func TestLEASE_028_PartyDetailFieldErrors(t *testing.T) {
	c := loadContract(t)
	const (
		only           = "leasing.party_person_only"
		onlyMessage    = "只有個人客戶可以填寫此欄位"
		invalid        = "platform.invalid_request"
		invalidMessage = "請求內容格式不正確"
	)
	for _, tc := range []struct {
		test, category, field, value, code, message string
	}{
		{"future", "person", "birthDate", "9999-12-31", "leasing.party_birth_date_in_future", "生日不可晚於今天"},
		{"company birthday", "company", "birthDate", "2000-02-29", only, onlyMessage},
		{"company address", "company", "registeredAddress", "測試路", only, onlyMessage},
		{"company occupation", "company", "occupation", "設計師", only, onlyMessage},
		{"long address", "person", "registeredAddress", strings.Repeat("址", 101), invalid, invalidMessage},
		{"long occupation", "person", "occupation", strings.Repeat("職", 51), invalid, invalidMessage},
		{"long contact", "person", "emergencyContact", strings.Repeat("人", 101), invalid, invalidMessage},
		{"NUL address", "person", "registeredAddress", "路\x00號", invalid, invalidMessage},
		{"NUL occupation", "person", "occupation", "設\x00計", invalid, invalidMessage},
		{"NUL contact", "company", "emergencyContact", "總\x00機", invalid, invalidMessage},
	} {
		t.Run(tc.test, func(t *testing.T) {
			s := newContractServer(t)
			body := partyWithDetails(t, tc.category, map[string]string{tc.field: tc.value})
			want := apigen.FieldError{Field: tc.field, Code: tc.code, Message: tc.message}
			for _, r := range []contractRequest{createParty(asStaff, "invalid", body), updateParty(asStaff, activeID, body)} {
				req, rec := s.send(r)
				c.validate(t, req, rec)
				if rec.Code != 422 {
					t.Errorf("%s: got %d %s, want 422", r.method, rec.Code, rec.Body)
					continue
				}
				p := decodeProblem(t, rec)
				if p.Code != tc.code || p.Title != tc.message || p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{want}) {
					t.Errorf("%s: got %s, want %v", r.method, rec.Body, want)
				}
			}
		})
	}
}
