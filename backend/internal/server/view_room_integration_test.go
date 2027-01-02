//go:build integration

package server_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// roomView sends GET /rooms/{id}, checks it against the contract and
// decodes a 200 response.
func roomView(t *testing.T, s contractServer, actor, id string) map[string]any {
	t.Helper()
	req, rec := s.send(viewRoom(actor, id))
	loadContract(t).validate(t, req, rec)
	var body map[string]any
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("GET /rooms/%s = %d %s, want 200", id, rec.Code, rec.Body)
	}
	return body
}

func roomRent(cycle string, monthlyRent, billingHalfMonths, amountDue int) map[string]any {
	return map[string]any{
		"cycle": cycle, "monthlyRent": float64(monthlyRent),
		"billingHalfMonths": float64(billingHalfMonths), "amountDue": float64(amountDue),
	}
}

func TestLEASE_021_ViewRoom(t *testing.T) {
	ctx := t.Context()
	tx, s := roomTestServer(t)
	// Name order (A, B, C) differs from ID order and from the order selected.
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility(id, category, name, status)
		VALUES ($1, 'room', 'C書桌', 'active'), ($2, 'room', 'A冷氣', 'inactive'), ($3, 'room', 'B衣櫥', 'active')`,
		adminID, pendingID, activeID); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type, floor, area_hundredths, status, notes, has_meter)
		VALUES ($1, '102', 'parking', 'B1', 1250, 'inactive', $2, false) RETURNING id`, pendingID, "朝南\n近電梯").Scan(&id); err != nil {
		t.Fatal(err)
	}
	// Stored out of the fixed order annual, semiannual, quarterly, monthly.
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months)
		VALUES ($1, 'monthly', 8001, 2), ($1, 'annual', 8000, 23), ($1, 'quarterly', 8500, 1)`, id); err != nil {
		t.Fatal(err)
	}
	// The property selects the same facilities, to compare both lists.
	for _, link := range []struct{ insert, owner string }{
		{"INSERT INTO leasing_room_facility(room_id, facility_id) VALUES ($1, $2), ($1, $3), ($1, $4)", id},
		{"INSERT INTO leasing_property_facility(property_id, facility_id) VALUES ($1, $2), ($1, $3), ($1, $4)", pendingID},
	} {
		if _, err := tx.Exec(ctx, link.insert, link.owner, activeID, adminID, pendingID); err != nil {
			t.Fatal(err)
		}
	}

	got := roomView(t, s, asStaff, id)
	want := map[string]any{
		"hasMeter":     false,
		"voidedLeases": []any{},
		"id":           id, "propertyId": pendingID, "propertyDisplayName": "大明", "number": "102", "type": "parking",
		"floor": "B1", "areaHundredths": float64(1250), "status": "inactive",
		"rents": []any{roomRent("annual", 8000, 23, 92000), roomRent("quarterly", 8500, 1, 4250), roomRent("monthly", 8001, 2, 8001)},
		"facilities": []any{
			map[string]any{"id": pendingID, "name": "A冷氣", "status": "inactive"},
			map[string]any{"id": activeID, "name": "B衣櫥", "status": "active"},
			map[string]any{"id": adminID, "name": "C書桌", "status": "active"},
		},
		"note": "朝南\n近電梯", "allowedActions": []any{"leasing.room.update", "leasing.room.restore"}, "blockedActions": []any{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	t.Run("every field of the list item", func(t *testing.T) {
		items := roomList(t, s, "?propertyId="+pendingID).Items
		i := slices.IndexFunc(items, func(item map[string]any) bool { return item["id"] == id })
		if i < 0 {
			t.Fatalf("room %s is not in the list %v", id, items)
		}
		for key, value := range items[i] {
			if !reflect.DeepEqual(got[key], value) {
				t.Errorf("%s = %v, want %v as in the list", key, got[key], value)
			}
		}
	})
	t.Run("facilities as the property shows them", func(t *testing.T) {
		_, rec := s.send(viewProperty(asStaff, pendingID))
		var property map[string]any
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &property) != nil || !reflect.DeepEqual(got["facilities"], property["facilities"]) {
			t.Errorf("property = %d %s, want facilities %v", rec.Code, rec.Body, got["facilities"])
		}
	})
	t.Run("not audited", func(t *testing.T) {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM platform_audit_log WHERE action = 'leasing.room.view'").Scan(&n); err != nil || n != 0 {
			t.Errorf("view audits = %d, %v, want none", n, err)
		}
	})
}

// A bare room of an ended property, viewed by an admin.
func TestViewRoomDefaults(t *testing.T) {
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, inactiveID, "1")
	// No note is an empty string, as on a property.
	want := map[string]any{
		"hasMeter":     true,
		"voidedLeases": []any{},
		"id":           id, "propertyId": inactiveID, "propertyDisplayName": "大明", "number": "1", "type": "suite",
		"floor": "", "status": "rentable", "rents": []any{}, "facilities": []any{}, "note": "",
		"allowedActions": []any{"leasing.room.update", "leasing.room.deactivate", "leasing.room.delete"}, "blockedActions": []any{},
	}
	if got := roomView(t, s, asAdmin, id); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestViewRoomNotFound(t *testing.T) {
	tx, s := roomTestServer(t)
	addRoom(t, tx, pendingID, "101")
	// pendingID is a property, not a room.
	for _, id := range []string{unknownID, pendingID} {
		req, rec := s.send(viewRoom(asStaff, id))
		loadContract(t).validate(t, req, rec)
		p := decodeProblem(t, rec)
		if rec.Code != 404 || p.Code != "leasing.room_not_found" || p.Title != "找不到此房間" {
			t.Errorf("GET /rooms/%s = %d %s, want 404 leasing.room_not_found", id, rec.Code, rec.Body)
		}
	}
}

func TestUnknownRentCycle(t *testing.T) {
	tx, s := roomTestServer(t)
	id := addRoom(t, tx, pendingID, "101")
	// Drop the checks only in this rolled-back transaction to simulate a
	// cycle introduced by a newer server.
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months)
		VALUES ($1, 'monthly', 8000, 2)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `
		DO $$ DECLARE c text; BEGIN
			FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'leasing_room_rent'::regclass AND contype = 'c' LOOP
				EXECUTE format('ALTER TABLE leasing_room_rent DROP CONSTRAINT %I', c);
			END LOOP;
		END $$;
		UPDATE leasing_room_rent SET cycle = 'weekly'`); err != nil {
		t.Fatal(err)
	}
	req, rec := s.send(viewRoom(asStaff, id))
	loadContract(t).validate(t, req, rec)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Errorf("unknown cycle = %d %s, want 500 platform.internal", rec.Code, rec.Body)
	}
}
