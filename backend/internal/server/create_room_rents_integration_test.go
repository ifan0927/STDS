//go:build integration

package server_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_020_CreateRoomRentMonthsOutOfRange(t *testing.T) {
	_, s := roomTestServer(t)
	c := loadContract(t)
	// Annual + 1 exceeds the contract limit. These values reach the domain.
	for _, tc := range []struct {
		name, cycle string
		halves      int
	}{
		{"LEASE-020 semiannual", "semiannual", 13},
		{"LEASE-020 quarterly", "quarterly", 7},
		{"LEASE-020 monthly", "monthly", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(roomWithRents(t, "101", rentInput(tc.cycle, 8001, tc.halves)))
			c.validate(t, req, rec)
			wantRoomError(t, rec, 422, apigen.FieldError{
				Field: "rents[0].billingHalfMonths", Code: "leasing.room_rent_months_out_of_range",
				Message: "計費月數不能超過這種繳法的月數",
			})
		})
	}
}

func TestLEASE_021_CreateRoomSortedAndStoredRents(t *testing.T) {
	tx, s := roomTestServer(t)
	c := loadContract(t)
	for _, tc := range []struct {
		name, number string
		input        []map[string]any
		want         []any
	}{
		{"LEASE-021 half month discount", "101", []map[string]any{
			rentInput("monthly", 8001, 2), rentInput("annual", 8000, 23),
			rentInput("quarterly", 8500, 6), rentInput("semiannual", 8001, 12),
		}, []any{
			roomRent("annual", 8000, 23, 92000), roomRent("semiannual", 8001, 12, 48006),
			roomRent("quarterly", 8500, 6, 25500), roomRent("monthly", 8001, 2, 8001),
		}},
		{"LEASE-021 partial cycles", "102", []map[string]any{
			rentInput("quarterly", 8500, 1), rentInput("semiannual", 8000, 11),
		}, []any{roomRent("semiannual", 8000, 11, 44000), roomRent("quarterly", 8500, 1, 4250)}},
		{"LEASE-020 annual maximum", "103", []map[string]any{
			rentInput("annual", math.MaxInt32, 24),
		}, []any{roomRent("annual", math.MaxInt32, 24, 25769803764)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(roomWithRents(t, tc.number, tc.input...))
			c.validate(t, req, rec)
			var got map[string]any
			if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
				t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
			}
			if !reflect.DeepEqual(got["rents"], tc.want) {
				t.Errorf("rents = %v, want %v", got["rents"], tc.want)
			}
			var count int
			err := tx.QueryRow(t.Context(), "SELECT count(*) FROM leasing_room_rent WHERE room_id = $1", got["id"]).Scan(&count)
			if err != nil || count != len(tc.input) {
				t.Fatalf("stored rents = %d, %v, want %d", count, err, len(tc.input))
			}
			for _, item := range tc.input {
				var amount, halves int
				err := tx.QueryRow(t.Context(), `SELECT monthly_rent, billing_half_months
					FROM leasing_room_rent WHERE room_id = $1 AND cycle = $2`, got["id"], item["cycle"]).Scan(&amount, &halves)
				if err != nil || amount != item["monthlyRent"] || halves != item["billingHalfMonths"] {
					t.Errorf("stored rent = %d, %d, %v, want %v", amount, halves, err, item)
				}
			}
		})
	}
}

func TestLEASE_020_SecondRentFailureRollsBackRoom(t *testing.T) {
	ctx := t.Context()
	tx, s := roomTestServer(t)
	// Sequence advances survive rollback. Only the second rent fails.
	_, err := tx.Exec(ctx, `CREATE SEQUENCE room_rent_attempt;
		ALTER TABLE leasing_room_rent ADD CONSTRAINT fail_second_rent
		CHECK (nextval('room_rent_attempt') <> 2) NOT VALID`)
	if err != nil {
		t.Fatal(err)
	}
	r := roomWithRents(t, "101", rentInput("annual", 8000, 23), rentInput("monthly", 9000, 2))
	_, rec := s.send(r)
	if rec.Code != 500 {
		t.Fatalf("second rent failure = %d %s, want 500", rec.Code, rec.Body)
	}
	var attempts, rooms, rents int
	err = tx.QueryRow(ctx, `SELECT last_value, (SELECT count(*) FROM leasing_room WHERE property_id = $1),
		(SELECT count(*) FROM leasing_room_rent) FROM room_rent_attempt`, pendingID).Scan(&attempts, &rooms, &rents)
	if err != nil || attempts != 2 || rooms != 0 || rents != 0 {
		t.Fatalf("attempts=%d rooms=%d rents=%d err=%v, want two attempts and no rows", attempts, rooms, rents, err)
	}
	_, retry := s.send(r)
	var got apigen.Room
	if retry.Code != 201 || json.Unmarshal(retry.Body.Bytes(), &got) != nil || len(got.Rents) != 2 {
		t.Errorf("retry = %d %s, want 201 with both rents", retry.Code, retry.Body)
	}
}
