package server_test

import (
	"math"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func rentInput(cycle string, amount, halves int) map[string]any {
	return map[string]any{"cycle": cycle, "monthlyRent": amount, "billingHalfMonths": halves}
}

func roomWithRents(t *testing.T, number string, rents ...map[string]any) contractRequest {
	t.Helper()
	if rents == nil {
		return contractRequest{method: "POST", path: "/rooms", actor: asStaff, idempotencyKey: t.Name(),
			body: `{"propertyId":"` + pendingID + `","number":"` + number + `","type":"suite","hasMeter":true}`}
	}
	return roomWithDetails(t, pendingID, number, map[string]any{"rents": rents})
}

func TestLEASE_020_CreateRoomRentErrors(t *testing.T) {
	c := loadContract(t)
	required := apigen.FieldError{Field: "rents", Code: "leasing.room_rents_required", Message: "至少填一種繳法"}
	monthly := rentInput("monthly", 8000, 2)
	for _, tc := range []struct {
		name  string
		rents []map[string]any
		want  apigen.FieldError
	}{
		{"LEASE-020 omitted", nil, required},
		{"LEASE-020 empty", []map[string]any{}, required},
		{"LEASE-020 repeated", []map[string]any{monthly, rentInput("monthly", 9000, 1)}, apigen.FieldError{
			Field: "rents[1].cycle", Code: "leasing.room_rent_cycle_repeated", Message: "同一種繳法只能填一次",
		}},
		{"LEASE-021 fractional due", []map[string]any{rentInput("annual", 8001, 23)}, apigen.FieldError{
			Field: "rents[0].billingHalfMonths", Code: "leasing.room_rent_due_not_whole", Message: "每期應繳必須是整數元，請調整月租金或計費月數",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newContractServer(t)
			req, rec := s.send(roomWithRents(t, "101", tc.rents...))
			c.validate(t, req, rec)
			p := decodeProblem(t, rec)
			if rec.Code != 422 || p.Code != tc.want.Code || p.Title != tc.want.Message ||
				p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{tc.want}) {
				t.Errorf("got %d %s, want 422 with only %v", rec.Code, rec.Body, tc.want)
			}
		})
	}
}

func TestLEASE_020_CreateRoomRentContractErrors(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct {
		name, field string
		value       any
	}{
		{"LEASE-020 unknown cycle", "cycle", "weekly"},
		{"LEASE-020 zero rent", "monthlyRent", 0},
		{"LEASE-020 negative rent", "monthlyRent", -1},
		{"LEASE-020 rent overflow", "monthlyRent", math.MaxInt32 + 1},
		{"LEASE-020 zero months", "billingHalfMonths", 0},
		{"LEASE-020 negative months", "billingHalfMonths", -1},
		{"LEASE-020 over twelve months", "billingHalfMonths", 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newContractServer(t)
			item := rentInput("annual", 8000, 24)
			item[tc.field] = tc.value
			req, rec := s.send(roomWithRents(t, "101", item))
			c.validate(t, req, rec)
			p := decodeProblem(t, rec)
			const invalid = "platform.invalid_request"
			if rec.Code != 422 || p.Code != invalid || p.Errors == nil || len(*p.Errors) != 1 ||
				(*p.Errors)[0].Field != "rents[0]."+tc.field || (*p.Errors)[0].Code != invalid {
				t.Errorf("got %d %s, want 422 %s on rents[0].%s", rec.Code, rec.Body, invalid, tc.field)
			}
		})
	}
}

func TestLEASE_021_CreateRoomAllRentAndFieldErrors(t *testing.T) {
	s := newContractServer(t)
	req, rec := s.send(roomWithRents(t, " 　 ",
		rentInput("monthly", 8001, 3), rentInput("annual", 8001, 23), rentInput("monthly", 9000, 2)))
	loadContract(t).validate(t, req, rec)
	want := []apigen.FieldError{
		{Field: "number", Code: "leasing.room_number_required", Message: "請輸入房號"},
		{Field: "rents[0].billingHalfMonths", Code: "leasing.room_rent_months_out_of_range", Message: "計費月數不能超過這種繳法的月數"},
		{Field: "rents[1].billingHalfMonths", Code: "leasing.room_rent_due_not_whole", Message: "每期應繳必須是整數元，請調整月租金或計費月數"},
		{Field: "rents[2].cycle", Code: "leasing.room_rent_cycle_repeated", Message: "同一種繳法只能填一次"},
	}
	p := decodeProblem(t, rec)
	if rec.Code != 422 || p.Errors == nil || len(*p.Errors) != len(want) {
		t.Fatalf("got %d %s, want 422 with all four errors", rec.Code, rec.Body)
	}
	for _, e := range want {
		if !slices.Contains(*p.Errors, e) {
			t.Errorf("missing %v in %s", e, rec.Body)
		}
	}
}
