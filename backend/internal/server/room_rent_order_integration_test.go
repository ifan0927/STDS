//go:build integration

package server_test

import (
	"reflect"
	"testing"
)

func TestLEASE_021_ViewRoomEveryCycle(t *testing.T) {
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, pendingID, "101")
	// Neither stored nor alphabetical order is the fixed order.
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months)
		VALUES ($1, 'monthly', 8001, 2), ($1, 'annual', 8000, 23), ($1, 'quarterly', 8500, 5), ($1, 'semiannual', 8001, 12)`,
		id); err != nil {
		t.Fatal(err)
	}
	want := []any{
		roomRent("annual", 8000, 23, 92000),
		roomRent("semiannual", 8001, 12, 48006),
		roomRent("quarterly", 8500, 5, 21250),
		roomRent("monthly", 8001, 2, 8001),
	}
	if got := roomView(t, s, asStaff, id)["rents"]; !reflect.DeepEqual(got, want) {
		t.Errorf("rents = %v, want %v", got, want)
	}
}
