package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

func (sampleRooms) RoomRentsByID(_ context.Context, id string) ([]domain.RoomRent, error) {
	if id != activeID {
		return nil, platform.New(domain.ErrRoomNotFound)
	}
	return []domain.RoomRent{
		{Cycle: domain.Annual, MonthlyRent: 6000, BillingHalfMonths: 22},
		{Cycle: domain.Semiannual, MonthlyRent: 6200, BillingHalfMonths: 11},
		{Cycle: domain.Monthly, MonthlyRent: 6500, BillingHalfMonths: 2},
	}, nil
}

func (*recordingRooms) RoomRentsByID(ctx context.Context, id string) ([]domain.RoomRent, error) {
	return sampleRooms{}.RoomRentsByID(ctx, id)
}

func rentPreview(actor, id, start, end, cycle string, monthly int) contractRequest {
	path := fmt.Sprintf("/rooms/%s/rent-periods?startDate=%s&endDate=%s&cycle=%s&monthlyRent=%d", id, start, end, cycle, monthly)
	return contractRequest{method: "GET", path: path, actor: actor}
}

func TestLEASE_032_RentPreviewResponse(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	period := func(start, end string, due int, partial bool) map[string]any {
		return map[string]any{
			"startDate": start, "endDate": end, "dueDate": start, "amountDue": float64(due), "partial": partial,
		}
	}
	for _, tc := range []struct {
		name          string
		req           contractRequest
		halves, total int
		periods       []any
	}{
		{
			"LEASE-032 monthly", rentPreview(asStaff, activeID, "2026-01-01", "2026-03-11", "monthly", 5800),
			2, 13723, []any{
				period("2026-01-01", "2026-01-31", 5800, false),
				period("2026-02-01", "2026-02-28", 5800, false),
				period("2026-03-01", "2026-03-11", 2123, true),
			},
		},
		{
			"LEASE-032 annual", rentPreview(asAdmin, activeID, "2026-01-01", "2027-12-20", "annual", 5000),
			22, 110000, []any{
				period("2026-01-01", "2026-12-31", 55000, false),
				period("2027-01-01", "2027-12-20", 55000, true),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(tc.req)
			c.validate(t, req, rec)
			want := map[string]any{
				"billingHalfMonths": float64(tc.halves), "periods": tc.periods,
				"totalAmount": float64(tc.total), "allowedActions": []any{},
			}
			var got map[string]any
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("got %d %s, want 200 %v", rec.Code, rec.Body, want)
			}
		})
	}
}

func TestLEASE_032_RentPreviewErrors(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	before := apigen.FieldError{Field: "endDate", Code: "leasing.lease_end_before_start", Message: "到期日不可早於起租日"}
	fraction := apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_due_not_whole", Message: "每期應繳必須是整數元，請調整月租金"}
	for _, tc := range []struct {
		name   string
		req    contractRequest
		status int
		want   apigen.FieldError
	}{
		{"LEASE-032 missing room", rentPreview(asStaff, unknownID, "2026-01-01", "2026-01-31", "monthly", 5800), 404,
			apigen.FieldError{Code: "leasing.room_not_found", Message: "找不到此房間"}},
		{"LEASE-032 end before start", rentPreview(asStaff, activeID, "2026-02-01", "2026-01-31", "monthly", 5800), 422, before},
		{"LEASE-032 too long", rentPreview(asStaff, activeID, "2026-01-01", "2046-01-01", "monthly", 5800), 422,
			apigen.FieldError{Field: "endDate", Code: "leasing.lease_too_long", Message: "租期最長 20 年"}},
		{"LEASE-032 unpriced cycle", rentPreview(asStaff, activeID, "2026-01-01", "2026-03-31", "quarterly", 5800), 409,
			apigen.FieldError{Field: "cycle", Code: "leasing.lease_cycle_not_priced", Message: "此房間沒有這個繳法的定價，請重新選擇"}},
		{"LEASE-032 fractional due", rentPreview(asStaff, activeID, "2026-01-01", "2026-06-30", "semiannual", 5001), 422, fraction},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(tc.req)
			c.validate(t, req, rec)
			p := decodeProblem(t, rec)
			if rec.Code != tc.status || p.Code != tc.want.Code || p.Title != tc.want.Message {
				t.Errorf("got %d %s, want %d %v", rec.Code, rec.Body, tc.status, tc.want)
			}
			if tc.want.Field == "" {
				if p.Errors != nil {
					t.Errorf("unexpected field errors: %v", *p.Errors)
				}
			} else if p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{tc.want}) {
				t.Errorf("got %s, want only %v", rec.Body, tc.want)
			}
		})
	}
	t.Run("LEASE-032 both fields", func(t *testing.T) {
		req, rec := s.send(rentPreview(asStaff, activeID, "2026-02-01", "2026-01-31", "semiannual", 5001))
		c.validate(t, req, rec)
		p := decodeProblem(t, rec)
		if rec.Code != 422 || p.Errors == nil || len(*p.Errors) != 2 ||
			!slices.Contains(*p.Errors, before) || !slices.Contains(*p.Errors, fraction) {
			t.Errorf("got %d %s, want 422 with %v and %v", rec.Code, rec.Body, before, fraction)
		}
	})
}

func TestLEASE_032_RentPreviewQuery(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, tc := range []struct{ field, value string }{
		{"startDate", ""}, {"endDate", ""}, {"cycle", ""}, {"monthlyRent", ""},
		{"monthlyRent", "0"}, {"monthlyRent", "2147483648"}, {"monthlyRent", "1.5"},
	} {
		t.Run(tc.field+"="+tc.value, func(t *testing.T) {
			q := url.Values{"startDate": {"2026-01-01"}, "endDate": {"2026-01-31"}, "cycle": {"monthly"}, "monthlyRent": {"5800"}}
			if tc.value == "" {
				q.Del(tc.field)
			} else {
				q.Set(tc.field, tc.value)
			}
			req, rec := s.send(contractRequest{method: "GET", actor: asStaff, path: "/rooms/" + activeID + "/rent-periods?" + q.Encode()})
			c.validate(t, req, rec)
			p := decodeProblem(t, rec)
			if rec.Code != 422 || p.Code != "platform.invalid_request" || p.Errors == nil ||
				len(*p.Errors) != 1 || (*p.Errors)[0].Field != tc.field || (*p.Errors)[0].Code != p.Code {
				t.Errorf("got %d %s, want 422 platform.invalid_request on %s", rec.Code, rec.Body, tc.field)
			}
		})
	}
	for _, amount := range []int{1, math.MaxInt32} {
		req, rec := s.send(rentPreview(asStaff, activeID, "2026-01-01", "2026-01-31", "monthly", amount))
		c.validate(t, req, rec)
		var got struct{ TotalAmount int }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.TotalAmount != amount {
			t.Errorf("monthlyRent=%d: got %d %s, want 200 with the full amount", amount, rec.Code, rec.Body)
		}
	}
}

func TestLEASE_032_RentPreviewForbidden(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, actor := range []string{activeID + ":scrivener_staff", pendingID + ":"} {
		req, rec := s.send(rentPreview(actor, activeID, "2026-01-01", "2026-01-31", "monthly", 5800))
		c.validate(t, req, rec)
		if rec.Code != 403 || decodeProblem(t, rec).Code != "platform.forbidden" {
			t.Errorf("as %s: got %d %s, want 403 platform.forbidden", actor, rec.Code, rec.Body)
		}
	}
}
